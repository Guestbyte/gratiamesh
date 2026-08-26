    (function () {
      const dotClasses = { ok: 'bg-emerald-400', error: 'bg-red-500', unknown: 'bg-gm-steel' };
      const badgeIds = ['api', 'db', 'bifrost'];

      async function checkHealth() {
        const allOk = { api: false, db: false, bifrost: false };
        try {
          const res = await fetch('/health', { cache: 'no-store' });
          if (!res.ok) throw new Error('unhealthy');
          const data = await res.json();
          allOk.api = true;
          allOk.db = data.db === 'ok';
          allOk.bifrost = data.bifrost === 'ok';
        } catch (_e) {
          /* all false by default */
        }

        badgeIds.forEach((id) => {
          const dot = document.getElementById('dot-' + id);
          if (!dot) return;
          const ok = allOk[id];
          dot.classList.remove(dotClasses.ok, dotClasses.error, dotClasses.unknown);
          dot.classList.add(ok ? dotClasses.ok : dotClasses.error);
        });

        // Login only needs API + DB. Bifrost/LLM gateway may be down without
        // blocking auth (chat/LLM features degrade later).
        const submitBtn = document.querySelector('button[type="submit"]');
        if (submitBtn) submitBtn.disabled = !(allOk.api && allOk.db);
      }

      checkHealth();
      setInterval(checkHealth, 5000);
    })();

    document.getElementById('login-form')?.addEventListener('submit', async (e) => {
      e.preventDefault();
      const err = document.getElementById('login-error');
      const email = document.getElementById('email')?.value;
      const password = document.getElementById('password')?.value;
      if (err) {
        err.classList.add('hidden');
        err.textContent = '';
      }
      try {
        const res = await fetch('/api/v1/auth/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ email, password }),
        });
        if (res.ok) {
          const data = await res.json().catch(() => null);
          const role = data?.user?.role;
          window.location.href = role === 'user' ? '/app/' : '/';
          return;
        }
        if (err) {
          err.textContent = 'Invalid credentials';
          err.classList.remove('hidden');
        }
      } catch (_e) {
        if (err) {
          err.textContent = 'Connection error';
          err.classList.remove('hidden');
        }
      }
    });

