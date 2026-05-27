// ==UserScript==
// @name         Sample Userscript
// @version      1.0.0
// @namespace    sample
// @include      https://example.com/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {
  var $ = {};

  $.isHotkey = function(e) {
    return e.shiftKey || e.altKey;
  };

  $.open = (typeof GM !== "undefined" && GM !== null ? GM.openInTab : void 0) != null ? GM.openInTab : function(url) {
    return window.open(url, '_blank');
  };

  $.debounce = function(fn, wait) {
    return fn;
  };
})();
