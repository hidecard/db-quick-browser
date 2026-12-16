package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/recovery"
	"dbquickbrowser/internal/routing"
	"dbquickbrowser/internal/sshtunnel"
)

// Read-replica routing (v0.10): a profile may link replica
// profile(s). On connect the first reachable same-driver replica
// is established read-only alongside the primary; reads route to
// it, writes/DDL/import/restore always stay on the primary
// (internal/routing decides). If the replica is down at connect
// time, or a read fails with a connection error, the read falls
// back to the primary and the result carries a RoutingNote —
// never silently. Replica lag is the operator's responsibility:
// the UI badge names where each read ran.

// replicaConn is one established replica connection.
type replicaConn struct {
	profile model.Profile
	db      *sql.DB
	dialect drivers.Dialect
	tunnel  *sshtunnel.Tunnel
}

func (r *replicaConn) close() {
	if r == nil {
		return
	}
	_ = r.db.Close()
	if r.tunnel != nil {
		_ = r.tunnel.Close()
	}
}

// close releases the primary and replica connections.
func (s *session) close() error {
	// Studio Phase 3: open tab transactions roll back on
	// disconnect/reconnect/shutdown — never a silent commit.
	s.rollbackAllTx()
	err := s.db.Close()
	if s.tunnel != nil {
		if terr := s.tunnel.Close(); err == nil {
			err = terr
		}
	}
	s.replica.close()
	if s.cross != nil {
		_ = s.cross.Close()
	}
	return err
}

// attachReplica tries each linked replica profile in order and
// attaches the first that connects. Failures become a routing
// note on the session, not a connect failure: the primary alone
// is always usable.
func (a *App) attachReplica(sess *session) {
	if len(sess.profile.ReplicaProfileIDs) == 0 {
		return
	}
	store, err := a.requireStore()
	if err != nil {
		sess.info.RoutingNote = "Replica routing unavailable: app storage could not be opened; reads use the primary."
		return
	}
	var notes []string
	for _, id := range sess.profile.ReplicaProfileIDs {
		if id == sess.profile.ID {
			notes = append(notes, "a profile cannot be its own replica")
			continue
		}
		replicaProfile, err := store.GetProfile(id)
		if err != nil {
			notes = append(notes, fmt.Sprintf("replica profile %d not found", id))
			continue
		}
		if !strings.EqualFold(replicaProfile.Driver, sess.profile.Driver) {
			notes = append(notes, fmt.Sprintf(
				"replica %q is %s, not %s — skipped",
				replicaProfile.Name, replicaProfile.Driver, sess.profile.Driver))
			continue
		}
		// The replica connection is always read-only, whatever
		// the replica profile says, and never chains further.
		replicaProfile.ReadOnly = true
		replicaProfile.ReplicaProfileIDs = nil
		replicaSess, err := a.establishOne(replicaProfile)
		if err != nil {
			notes = append(notes, fmt.Sprintf(
				"replica %q unavailable (%s)", replicaProfile.Name,
				mapError(err).Error()))
			continue
		}
		sess.replica = &replicaConn{
			profile: replicaSess.profile, db: replicaSess.db,
			dialect: replicaSess.dialect, tunnel: replicaSess.tunnel,
		}
		sess.info.ReplicaName = replicaProfile.Name
		if len(notes) > 0 {
			sess.info.RoutingNote = "Reads route to replica " +
				replicaProfile.Name + " (" + strings.Join(notes, "; ") + ")."
		}
		return
	}
	sess.info.RoutingNote = "No replica reachable (" +
		strings.Join(notes, "; ") + "); reads use the primary."
}

// readTarget picks the connection for one operation.
func (s *session) readTarget(op routing.Op, kind drivers.StmtKind) (
	db *sql.DB, d drivers.Dialect, routedTo string, decision routing.Decision) {
	decision = routing.Decide(op, kind, s.replica != nil)
	if decision.Target == routing.Replica {
		return s.replica.db, s.replica.dialect,
			"replica:" + s.replica.profile.Name, decision
	}
	return s.db, s.dialect, "primary", decision
}

// isReplicaDown reports whether err looks like the replica
// connection died (vs a SQL error, which must surface as-is).
func isReplicaDown(err error) bool {
	if err == nil {
		return false
	}
	if recovery.IsConnectionLost(err) {
		return true
	}
	if ae, ok := mapError(err).(*model.AppError); ok {
		switch ae.Code {
		case "connection_lost", "connect_failed", "connect_timeout":
			return true
		}
	}
	return false
}

// runRead executes fn on the routed connection. A read that
// fails because the replica went down is retried once on the
// primary with a note; SQL errors are returned untouched.
func runRead[T any](s *session, op routing.Op, kind drivers.StmtKind,
	fn func(db *sql.DB, d drivers.Dialect) (T, error)) (
	result T, routedTo, note string, err error) {
	db, d, routedTo, decision := s.readTarget(op, kind)
	if decision.Target == routing.Replica {
		// Replica connections are forced read-only; refresh an
		// Oracle snapshot so reads are not stale / ORA-01466.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = drivers.RefreshReadOnly(ctx, db, d)
		cancel()
	}
	result, err = fn(db, d)
	if err == nil || decision.Target != routing.Replica || !isReplicaDown(err) {
		return result, routedTo, "", err
	}
	result, err = fn(s.db, s.dialect)
	note = fmt.Sprintf("Replica %q was unreachable; this read ran on the primary instead.",
		s.replica.profile.Name)
	return result, "primary", note, err
}

// replicaPingOK preflights the replica before a streaming export
// (which cannot retry mid-file). Returns the connection to use
// plus routing labels.
func (s *session) exportTarget() (db *sql.DB, d drivers.Dialect, routedTo, note string) {
	db, d, routedTo, decision := s.readTarget(routing.OpExport, "")
	if decision.Target != routing.Replica {
		if s.profile.ReadOnly {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = drivers.RefreshReadOnly(ctx, db, d)
			cancel()
		}
		return db, d, routedTo, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = drivers.RefreshReadOnly(ctx, db, d)
	if err := db.PingContext(ctx); err != nil {
		return s.db, s.dialect, "primary", fmt.Sprintf(
			"Replica %q was unreachable; this export ran on the primary instead.",
			s.replica.profile.Name)
	}
	return db, d, routedTo, ""
}

// routedToIsReplica reports whether db is the session's replica.
func routedToIsReplica(db *sql.DB, s *session) bool {
	return s.replica != nil && db == s.replica.db
}
