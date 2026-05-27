// ==UserScript==
// @name         Sample Userscript
// @version      1.1.0+local
// @namespace    sample
// @include      https://example.com/*
// @include      https://example.org/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {
  var $ = {};

  $.isHotkey = function(e) {
    return e.shiftKey || e.altKey;
  };

  $.open = function(url) {
    if (typeof GM !== "undefined" && GM !== null && GM.openInTab) {
      return GM.openInTab(url, true);
    } else {
      return window.open(url, '_blank');
    }
  };

  $.debounce = function(fn, wait) {
    return fn;
  };
})();
