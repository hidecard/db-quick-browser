/* Progressive enhancement: upgrade download buttons from the
   releases/latest page to direct asset links via the GitHub API.
   Any failure (offline, rate limit) silently keeps the fallback. */
(function () {
  "use strict";
  var latestTag = null;

  function showTag() {
    if (!latestTag) return;
    var el = document.getElementById("latest-version");
    if (el) el.textContent = latestTag;
  }
  document.addEventListener("dbqb-lang", showTag);

  if (!window.fetch) return;
  fetch("https://api.github.com/repos/hidecard/db-quick-browser/releases/latest", {
    headers: { Accept: "application/vnd.github+json" }
  }).then(function (r) {
    if (!r.ok) throw new Error("HTTP " + r.status);
    return r.json();
  }).then(function (rel) {
    if (rel.tag_name) { latestTag = rel.tag_name; showTag(); }
    var assets = rel.assets || [];
    function find(re) {
      for (var i = 0; i < assets.length; i++) {
        if (re.test(assets[i].name)) return assets[i].browser_download_url;
      }
      return null;
    }
    var picks = {
      windows: find(/_windows_amd64_installer\.exe$/),
      linux: find(/_amd64\.deb$/),
      macos: find(/_macos\.dmg$/),
      cli: null /* three CLI files; keep the release page link */
    };
    Object.keys(picks).forEach(function (key) {
      if (!picks[key]) return;
      var a = document.querySelector('.dl-asset[data-asset="' + key + '"]');
      if (a) a.href = picks[key];
    });
  }).catch(function () { /* fallback links already in the HTML */ });
})();
