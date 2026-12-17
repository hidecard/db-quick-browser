import { lazy } from 'react';

// Moved verbatim from App.tsx (monolith split).
// Heavy/rare views are code-split: they load on first open, keeping the
// initial bundle (grid + SQL runner) lean.
// Studio Phase 4: unified Schema Designer canvas (React Flow) replaces
// the read-only ERD view; lazy so @xyflow/react stays out of the main bundle.
export const DesignerView = lazy(() => import('./designer').then((m) => ({ default: m.DesignerView })));
export const CompareView = lazy(() => import('./v15').then((m) => ({ default: m.CompareView })));
// Studio Phases 5/6: comparison + migration studio (lazy, kept mounted
// once opened so compare/plan/history state survives tab switches).
export const MigrationStudioView = lazy(() => import('./migration').then((m) => ({ default: m.MigrationStudioView })));
export const SnapshotView = lazy(() => import('./groupc').then((m) => ({ default: m.SnapshotView })));
export const CsvImportModal = lazy(() => import('./v15').then((m) => ({ default: m.CsvImportModal })));
export const ExploreView = lazy(() => import('./phase9'));
export const BulkEditModal = lazy(() => import('./studio78').then((m) => ({ default: m.BulkEditModal })));
export const BackupStudioView = lazy(() => import('./studio11').then((m) => ({ default: m.BackupStudioView })));
export const ProjectsView = lazy(() => import('./studio12').then((m) => ({ default: m.ProjectsView })));
export const DataEngineeringView = lazy(() => import('./studio910').then((m) => ({ default: m.DataEngineeringView })));
export const TestingView = lazy(() => import('./studio910').then((m) => ({ default: m.TestingView })));
export const JsonEditDrawer = lazy(() => import('./phase6').then((m) => ({ default: m.JsonEditDrawer })));
export const UpdateBanner = lazy(() => import('./phase7').then((m) => ({ default: m.UpdateBanner })));
export const AISettingsSection = lazy(() => import('./phase6').then((m) => ({ default: m.AISettingsSection })));
export const FakeDataModal = lazy(() => import('./phase6').then((m) => ({ default: m.FakeDataModal })));
export const DesignerModal = lazy(() => import('./phase7').then((m) => ({ default: m.DesignerModal })));
export const IndexAdvisorModal = lazy(() => import('./phase7').then((m) => ({ default: m.IndexAdvisorModal })));
export const RestoreModal = lazy(() => import('./phase7').then((m) => ({ default: m.RestoreModal })));
export const UpdateSettingsSection = lazy(() => import('./phase7').then((m) => ({ default: m.UpdateSettingsSection })));
export const PowerView = lazy(() => import('./phase8').then((m) => ({ default: m.PowerView })));
export const QueryBuilderView = lazy(() => import('./v080').then((m) => ({ default: m.QueryBuilderView })));
export const PluginManagerSection = lazy(() => import('./plugins').then((m) => ({ default: m.PluginManagerSection })));
export const LicenseSettingsSection = lazy(() => import('./edition').then((m) => ({ default: m.LicenseSettingsSection })));
export const AuditExportPanel = lazy(() => import('./auditexport').then((m) => ({ default: m.AuditExportPanel })));
