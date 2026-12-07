// Dark mode. Loaded blocking in <head> on purpose: the theme is applied before the
// page is painted, so there is no flash of the wrong color scheme.
//
// Without a stored choice the page follows the system setting (and its changes).
// Every element with [data-theme-toggle] switches between light and dark and stores
// the choice in localStorage. The class "dark" on <html> activates the dark theme
// (see @custom-variant dark in assets/css/globals.css).
(function () {
  "use strict";

  var KEY = "theme"; // "light" | "dark"; absent = follow the system setting
  var media = window.matchMedia("(prefers-color-scheme: dark)");

  function read() {
    try {
      var v = window.localStorage.getItem(KEY);
      return v === "light" || v === "dark" ? v : null;
    } catch (e) {
      return null; // storage blocked, e.g. by privacy settings
    }
  }

  // Kept in memory too, so the toggle works even when storage is blocked.
  var choice = read();

  function isDark() {
    return choice ? choice === "dark" : media.matches;
  }

  function apply() {
    var dark = isDark();
    var root = document.documentElement;
    root.classList.toggle("dark", dark);
    root.style.colorScheme = dark ? "dark" : "light"; // native scrollbars and form controls
    var toggles = document.querySelectorAll("[data-theme-toggle]");
    for (var i = 0; i < toggles.length; i++) {
      toggles[i].setAttribute("aria-pressed", dark ? "true" : "false");
    }
  }

  apply();

  // Follow the system setting while the user has not chosen.
  media.addEventListener("change", apply);

  // The toggles do not exist yet while <head> runs: set their state once they do.
  document.addEventListener("DOMContentLoaded", apply);

  // Event delegation: works for toggles added later (e.g. by htmx) as well.
  document.addEventListener("click", function (event) {
    var target = event.target;
    if (!(target instanceof Element) || !target.closest("[data-theme-toggle]")) {
      return;
    }
    choice = isDark() ? "light" : "dark";
    try {
      window.localStorage.setItem(KEY, choice);
    } catch (e) {
      // not persisted; the choice still applies until the next page load
    }
    apply();
  });

  // Keep other open tabs in sync.
  window.addEventListener("storage", function (event) {
    if (event.key === KEY) {
      choice = read();
      apply();
    }
  });
})();
