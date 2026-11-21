/* g2AgentEditTocPart — sticky “On this page” jump links */
(function () {
  window.g2AgentEditTocPart = function () {
    return {
      tocSection: '',

      jumpToSection(id) {
        if (!id) return;
        // $el may be the clicked TOC button; scope to the page root.
        const root =
          (this.$el && this.$el.closest && this.$el.closest('.g2-page')) ||
          document.querySelector('.g2-page');
        if (!root) return;
        const el = root.querySelector('[data-aedit-sec="' + id + '"]');
        if (!el) return;
        if (el.tagName === 'DETAILS') {
          el.open = true;
        }
        this.tocSection = id;
        const y = el.getBoundingClientRect().top + window.scrollY - 110;
        window.scrollTo({ top: Math.max(0, y), behavior: 'smooth' });
        const focusable = el.querySelector('input, textarea, select, button, summary');
        if (focusable && typeof focusable.focus === 'function') {
          try {
            focusable.focus({ preventScroll: true });
          } catch (_e) {
            /* ignore */
          }
        }
      },
    };
  };
})();
