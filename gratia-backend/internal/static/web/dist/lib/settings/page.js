(function () {
      function readInt(id, fallback, min, max) {
        const el = document.getElementById(id);
        let n = el ? parseInt(el.value, 10) : fallback;
        if (!Number.isFinite(n)) n = fallback;
        return Math.max(min, Math.min(n, max));
      }

      function showError(msg) {
        const el = document.getElementById('settings-error');
        if (!el) return;
        if (!msg) {
          el.classList.add('hidden');
          el.textContent = '';
          return;
        }
        el.textContent = msg;
        el.classList.remove('hidden');
      }

      function setAvatarStatus(msg, isError) {
        const st = document.getElementById('app-brand-avatar-status');
        if (!st) return;
        if (!msg) {
          st.classList.add('hidden');
          st.textContent = '';
          return;
        }
        st.textContent = msg;
        st.classList.remove('hidden');
        st.style.color = isError ? 'var(--danger)' : 'var(--text-muted)';
      }

      function setSaveStatus(msg, isError) {
        const st = document.getElementById('app-settings-save-status');
        if (!st) return;
        if (!msg) {
          st.classList.add('hidden');
          st.textContent = '';
          st.style.color = '';
          return;
        }
        st.textContent = msg;
        st.classList.remove('hidden');
        st.style.color = isError ? 'var(--danger)' : 'var(--success)';
      }

      function fillForm(d) {
        const dn = document.getElementById('app-display-name');
        if (dn) dn.value = d.app_display_name || 'GratiaMesh';
        const logl = document.getElementById('app-log-level');
        if (logl) logl.value = String(d.application_log_level || 'INFO').toUpperCase() === 'DEBUG' ? 'DEBUG' : 'INFO';
        const mcu = document.getElementById('app-max-concurrent-upstream');
        if (mcu) mcu.value = String(d.max_concurrent_upstream != null ? d.max_concurrent_upstream : 200);
        const mcj = document.getElementById('app-max-concurrent-jobs');
        if (mcj) mcj.value = String(d.max_concurrent_jobs != null ? d.max_concurrent_jobs : 4);
        const jrd = document.getElementById('app-job-retention-days');
        if (jrd) jrd.value = String(d.job_retention_days != null ? d.job_retention_days : 60);
        const cs = document.getElementById('app-chunk-size');
        if (cs) cs.value = String(d.default_chunk_size != null ? d.default_chunk_size : 800);
        const co = document.getElementById('app-chunk-overlap');
        if (co) co.value = String(d.default_chunk_overlap != null ? d.default_chunk_overlap : 100);
        const rle = document.getElementById('app-rate-limit-enabled');
        if (rle) rle.checked = !!d.rate_limit_enabled;
        const rlp = document.getElementById('app-rate-limit-per-minute');
        if (rlp) rlp.value = String(d.rate_limit_per_minute != null ? d.rate_limit_per_minute : 250);
        const dsh = document.getElementById('app-dashboard-stats-hours');
        if (dsh) dsh.value = String(d.dashboard_stats_hours != null ? d.dashboard_stats_hours : 24);
        const s3o = document.getElementById('app-knowledge-s3-max-objects');
        if (s3o) s3o.value = String(d.knowledge_s3_max_objects != null ? d.knowledge_s3_max_objects : 10000);
        const s3e = document.getElementById('app-knowledge-s3-max-enqueue');
        if (s3e) s3e.value = String(d.knowledge_s3_max_enqueue != null ? d.knowledge_s3_max_enqueue : 5000);
        const s3b = document.getElementById('app-knowledge-s3-enqueue-batch');
        if (s3b) s3b.value = String(d.knowledge_s3_enqueue_batch != null ? d.knowledge_s3_enqueue_batch : 100);
        const s3p = document.getElementById('app-knowledge-ingest-max-pending');
        if (s3p) s3p.value = String(d.knowledge_ingest_max_pending != null ? d.knowledge_ingest_max_pending : 2000);
        const prev = document.getElementById('app-brand-avatar-preview');
        if (prev) {
          if (d.avatar_url) {
            prev.src = d.avatar_url + '?t=' + Date.now();
            prev.hidden = false;
          } else {
            prev.removeAttribute('src');
            prev.hidden = true;
          }
        }
        const tz = document.getElementById('app-token-quota-tz');
        if (tz) tz.value = d.token_quota_timezone || 'UTC';
        if (window.GMTokenQuota) {
          const defTz = d.token_quota_timezone || 'UTC';
          // Settings defaults: no "inherit" — unlimited or custom.
          GMTokenQuota.fill('tq-user', d.default_user_token_quota, { defaultTz: defTz, forceMode: d.default_user_token_quota == null ? 'unlimited' : undefined });
          if (d.default_user_token_quota == null) {
            const m = document.getElementById('tq-user-mode');
            if (m) m.value = 'unlimited';
            GMTokenQuota.sync('tq-user');
          }
          GMTokenQuota.fill('tq-agent', d.default_agent_token_quota, { defaultTz: defTz });
          if (d.default_agent_token_quota == null) {
            const m = document.getElementById('tq-agent-mode');
            if (m) m.value = 'unlimited';
            GMTokenQuota.sync('tq-agent');
          }
          GMTokenQuota.fill('tq-llm', d.default_llm_token_quota, { defaultTz: defTz });
          if (d.default_llm_token_quota == null) {
            const m = document.getElementById('tq-llm-mode');
            if (m) m.value = 'unlimited';
            GMTokenQuota.sync('tq-llm');
          }
        }

        // Extraction (Fase 1). The form radio + max-bytes + OCR checkbox
        // are filled from the row returned by /app-settings; capabilities
        // (Tika reachability) is fetched separately and updates the banner.
        const mode = (d.extraction_mode || 'tika').toLowerCase();
        document.querySelectorAll('input[name="app-extraction-mode"]').forEach((r) => {
          r.checked = (r.value || '').toLowerCase() === mode;
        });
        updateSettingsInternalHint(mode);
        const mb = document.getElementById('app-extraction-max-bytes');
        if (mb) mb.value = String(d.extraction_max_bytes != null ? d.extraction_max_bytes : 52428800);
        const ocr = document.getElementById('app-extraction-ocr-enabled');
        if (ocr) ocr.checked = !!d.extraction_ocr_enabled;
        const ocrLlm = document.getElementById('app-extraction-ocr-llm');
        if (ocrLlm) {
          const want = d.extraction_ocr_llm_id || '';
          if (want && ![...ocrLlm.options].some((o) => o.value === want)) {
            const opt = document.createElement('option');
            opt.value = want;
            opt.textContent = want + ' (saved)';
            ocrLlm.appendChild(opt);
          }
          ocrLlm.value = want;
        }
        const ocrCfg = document.getElementById('app-extraction-ocr-config');
        if (ocrCfg) {
          try {
            ocrCfg.value = JSON.stringify(d.extraction_ocr_config || {}, null, 2);
          } catch (_) {
            ocrCfg.value = '{}';
          }
        }
        fillEntityExtractionLLMSelect(d.entity_extraction_llm_id || '');
      }

      async function fillEntityExtractionLLMSelect(selectedId) {
        const sel = document.getElementById('app-entity-extraction-llm');
        if (!sel) return;
        const prev = selectedId || sel.value || '';
        try {
          const res = await fetch('/api/v1/llm', { credentials: 'include' });
          if (!res.ok) return;
          const list = await res.json();
          const chat = (Array.isArray(list) ? list : []).filter((llm) => {
            if (llm.enabled === false) return false;
            const t = (llm.type || llm.extra?.sofia?.type || 'llm').toLowerCase();
            return t === 'llm' || t === 'chat';
          });
          sel.innerHTML = '<option value="">— Use fallback (deepseek-v4-flash) —</option>';
          chat.forEach((llm) => {
            const opt = document.createElement('option');
            opt.value = llm.id;
            opt.textContent = (llm.name || llm.id) + (llm.model_name || llm.modelName ? ' · ' + (llm.model_name || llm.modelName) : '');
            sel.appendChild(opt);
          });
          if (prev && ![...sel.options].some((o) => o.value === prev)) {
            const opt = document.createElement('option');
            opt.value = prev;
            opt.textContent = prev + ' (saved)';
            sel.appendChild(opt);
          }
          sel.value = prev;
        } catch (_) {
          /* keep existing options */
        }
      }

      function mountFinopsQuotas() {
        if (!window.GMTokenQuota) return;
        const mounts = [
          ['settings-quota-user', 'tq-user', 'Default · Users'],
          ['settings-quota-agent', 'tq-agent', 'Default · Agents'],
          ['settings-quota-llm', 'tq-llm', 'Default · LLMs'],
        ];
        mounts.forEach(([id, prefix, title]) => {
          const el = document.getElementById(id);
          if (!el || el.dataset.mounted) return;
          el.innerHTML = GMTokenQuota.fieldsetHTML(prefix, title, false);
          el.dataset.mounted = '1';
          GMTokenQuota.bind(prefix);
        });
      }

      async function saveFinops() {
        showError('');
        const st = document.getElementById('app-settings-finops-save-status');
        if (st) {
          st.classList.add('hidden');
          st.textContent = '';
        }
        const tzEl = document.getElementById('app-token-quota-tz');
        const tz = (tzEl && tzEl.value.trim()) || 'UTC';
        const body = {
          token_quota_timezone: tz,
          default_user_token_quota: GMTokenQuota.read('tq-user'),
          default_agent_token_quota: GMTokenQuota.read('tq-agent'),
          default_llm_token_quota: GMTokenQuota.read('tq-llm'),
        };
        // Unlimited → {limit_tokens:0}; inherit not used on settings (read returns null for inherit — map to null clear)
        try {
          const res = await fetch('/api/v1/app-settings', {
            method: 'PATCH',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          if (!res.ok) {
            const j = await res.json().catch(() => ({}));
            throw new Error(j.error || 'HTTP ' + res.status);
          }
          const d = await res.json();
          fillForm(d);
          if (st) {
            st.textContent = 'FinOps saved.';
            st.classList.remove('hidden');
            setTimeout(() => st.classList.add('hidden'), 4000);
          }
        } catch (e) {
          showError(e.message || String(e));
        }
      }

      async function loadSettings() {
        showError('');
        try {
          const res = await fetch('/api/v1/app-settings', { credentials: 'include' });
          if (res.status === 403) throw new Error('Admin access required');
          if (!res.ok) throw new Error('HTTP ' + res.status);
          const d = await res.json();
          fillForm(d);
        } catch (e) {
          showError(e.message || String(e));
        }
      }

      async function saveSettings() {
        showError('');
        setSaveStatus('');
        const btn = document.getElementById('app-settings-save');
        const prev = btn ? btn.textContent : '';
        if (btn) {
          btn.disabled = true;
          btn.textContent = 'Saving…';
        }
        const dn = document.getElementById('app-display-name');
        const name = dn ? String(dn.value || '').trim() || 'GratiaMesh' : 'GratiaMesh';
        const logSel = document.getElementById('app-log-level');
        const logLevel = logSel && logSel.value === 'DEBUG' ? 'DEBUG' : 'INFO';
        const mcu = document.getElementById('app-max-concurrent-upstream');
        let maxUpstream = mcu ? parseInt(mcu.value, 10) : 200;
        if (!Number.isFinite(maxUpstream)) maxUpstream = 200;
        maxUpstream = Math.max(1, Math.min(maxUpstream, 10000));
        const cs = document.getElementById('app-chunk-size');
        let chunkSize = cs ? parseInt(cs.value, 10) : 800;
        if (!Number.isFinite(chunkSize)) chunkSize = 800;
        chunkSize = Math.max(64, Math.min(chunkSize, 32000));
        const co = document.getElementById('app-chunk-overlap');
        let chunkOverlap = co ? parseInt(co.value, 10) : 100;
        if (!Number.isFinite(chunkOverlap)) chunkOverlap = 100;
        chunkOverlap = Math.max(0, Math.min(chunkOverlap, 8000));
        const rle = document.getElementById('app-rate-limit-enabled');
        const rlp = document.getElementById('app-rate-limit-per-minute');
        let ratePerMin = rlp ? parseInt(rlp.value, 10) : 250;
        if (!Number.isFinite(ratePerMin)) ratePerMin = 250;
        ratePerMin = Math.max(1, Math.min(ratePerMin, 100000));
        const dsh = document.getElementById('app-dashboard-stats-hours');
        let dashHours = dsh ? parseInt(dsh.value, 10) : 24;
        if (!Number.isFinite(dashHours)) dashHours = 24;
        dashHours = Math.max(1, Math.min(dashHours, 720));

        try {
          const res = await fetch('/api/v1/app-settings', {
            method: 'PATCH',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              app_display_name: name.slice(0, 128),
              application_log_level: logLevel,
              max_concurrent_upstream: maxUpstream,
              max_concurrent_jobs: readInt('app-max-concurrent-jobs', 4, 1, 64),
              job_retention_days: readInt('app-job-retention-days', 60, 1, 3650),
              default_chunk_size: chunkSize,
              default_chunk_overlap: chunkOverlap,
              rate_limit_enabled: !!rle?.checked,
              rate_limit_per_minute: ratePerMin,
              dashboard_stats_hours: dashHours,
              knowledge_s3_max_objects: readInt('app-knowledge-s3-max-objects', 10000, 1, 1000000),
              knowledge_s3_max_enqueue: readInt('app-knowledge-s3-max-enqueue', 5000, 1, 1000000),
              knowledge_s3_enqueue_batch: readInt('app-knowledge-s3-enqueue-batch', 100, 1, 10000),
              knowledge_ingest_max_pending: readInt('app-knowledge-ingest-max-pending', 2000, 1, 1000000),
            }),
          });
          if (!res.ok) {
            const j = await res.json().catch(() => ({}));
            throw new Error(j.error || 'HTTP ' + res.status);
          }
          const d = await res.json();
          fillForm(d);
          if (window.gmApplyBranding) window.gmApplyBranding({ app_display_name: d.app_display_name, avatar_url: d.avatar_url });
          setSaveStatus('Settings saved.');
          setTimeout(() => setSaveStatus(''), 4000);
        } catch (e) {
          showError(e.message || String(e));
        } finally {
          if (btn) {
            btn.disabled = false;
            btn.textContent = prev || 'Save';
          }
        }
      }

      async function uploadAvatar() {
        showError('');
        setAvatarStatus('');
        const input = document.getElementById('app-brand-avatar-file');
        const file = input && input.files && input.files[0];
        if (!file) {
          setAvatarStatus('Choose an image file first.', true);
          return;
        }
        const fd = new FormData();
        fd.append('file', file);
        try {
          const res = await fetch('/api/v1/app-settings/branding/avatar', {
            method: 'POST',
            credentials: 'include',
            body: fd,
          });
          if (res.status === 413) throw new Error('File too large (max 2 MB)');
          if (!res.ok) {
            const j = await res.json().catch(() => ({}));
            throw new Error(j.error || 'HTTP ' + res.status);
          }
          const d = await res.json();
          fillForm(d);
          if (window.gmApplyBranding) window.gmApplyBranding({ app_display_name: d.app_display_name, avatar_url: d.avatar_url });
          setAvatarStatus('Avatar updated. Stored in database.');
          if (input) input.value = '';
        } catch (e) {
          setAvatarStatus(e.message || String(e), true);
        }
      }

      async function removeAvatar() {
        showError('');
        setAvatarStatus('');
        try {
          const res = await fetch('/api/v1/app-settings/branding/avatar', {
            method: 'DELETE',
            credentials: 'include',
          });
          if (!res.ok) throw new Error('HTTP ' + res.status);
          const d = await res.json();
          fillForm(d);
          if (window.gmApplyBranding) window.gmApplyBranding({ app_display_name: d.app_display_name, avatar_url: d.avatar_url });
          setAvatarStatus('Avatar removed.');
        } catch (e) {
          setAvatarStatus(e.message || String(e), true);
        }
      }

      function setExtractionSaveStatus(msg, isError) {
        const st = document.getElementById('app-settings-extraction-save-status');
        if (!st) return;
        if (!msg) {
          st.classList.add('hidden');
          st.textContent = '';
          st.style.color = '';
          return;
        }
        st.textContent = msg;
        st.classList.remove('hidden');
        st.style.color = isError ? 'var(--danger)' : 'var(--success)';
      }

      async function loadExtractionCapabilities() {
        const banner = document.getElementById('settings-extraction-tika-warn');
        const readyEl = document.getElementById('app-extraction-ocr-ready');
        try {
          const res = await fetch('/api/v1/app-settings/extraction-capabilities', { credentials: 'include' });
          if (!res.ok) {
            if (readyEl) {
              readyEl.textContent = res.status === 403
                ? 'Admin access required to list vision LLMs.'
                : 'Could not load vision LLMs (HTTP ' + res.status + ').';
              readyEl.style.color = 'var(--danger)';
            }
            return;
          }
          const d = await res.json();
          const modeRadio = document.querySelector('input[name="app-extraction-mode"]:checked');
          const activeMode = modeRadio ? modeRadio.value : (d.global_mode || 'tika');
          if (banner) {
            banner.classList.toggle('hidden', !(!d.tika_reachable && activeMode === 'tika'));
          }
          updateSettingsInternalHint(activeMode);
          fillVisionLLMSelect(d.vision_llms || [], d.ocr_llm_id || '');
          if (readyEl) {
            if (!(d.vision_llms || []).length) {
              readyEl.textContent = 'No vision-capable LLMs matched the filter — check LLMs page (enabled models).';
              readyEl.style.color = 'var(--badge-warning-fg)';
            } else if (d.ocr_enabled && d.ocr_ready) {
              readyEl.textContent = 'OCR ready (vision LLM configured).';
              readyEl.style.color = 'var(--success)';
            } else if (d.ocr_enabled) {
              readyEl.textContent = 'OCR enabled but no vision LLM selected — enable will no-op until you pick one.';
              readyEl.style.color = 'var(--badge-warning-fg)';
            } else {
              readyEl.textContent = 'OCR disabled.';
              readyEl.style.color = '';
            }
          }
        } catch (_) {
          if (readyEl) {
            readyEl.textContent = 'Could not load vision LLMs.';
            readyEl.style.color = 'var(--danger)';
          }
        }
      }

      function fillVisionLLMSelect(list, selectedId) {
        const sel = document.getElementById('app-extraction-ocr-llm');
        if (!sel) return;
        const prev = selectedId || sel.value || '';
        sel.innerHTML = '<option value="">— Select vision-capable LLM —</option>';
        (list || []).forEach((llm) => {
          const opt = document.createElement('option');
          opt.value = llm.id;
          opt.textContent = (llm.name || llm.id) + (llm.model ? ' · ' + llm.model : '');
          sel.appendChild(opt);
        });
        if (prev) {
          if (![...sel.options].some((o) => o.value === prev)) {
            const opt = document.createElement('option');
            opt.value = prev;
            opt.textContent = prev + ' (saved)';
            sel.appendChild(opt);
          }
          sel.value = prev;
        }
      }

      function updateSettingsInternalHint(mode) {
        const hint = document.getElementById('settings-extraction-internal-hint');
        if (!hint) return;
        hint.classList.toggle('hidden', (mode || '') !== 'internal');
      }

      async function saveExtractionSettings() {
        showError('');
        setExtractionSaveStatus('');
        const btn = document.getElementById('app-settings-extraction-save');
        const prev = btn ? btn.textContent : '';
        if (btn) {
          btn.disabled = true;
          btn.textContent = 'Saving…';
        }
        const modeEl = document.querySelector('input[name="app-extraction-mode"]:checked');
        const mode = modeEl ? modeEl.value : 'tika';
        const mbEl = document.getElementById('app-extraction-max-bytes');
        let maxBytes = mbEl ? parseInt(mbEl.value, 10) : 52428800;
        if (!Number.isFinite(maxBytes)) maxBytes = 52428800;
        maxBytes = Math.max(1048576, Math.min(maxBytes, 524288000));
        const ocrEnabled = document.getElementById('app-extraction-ocr-enabled')?.checked === true;
        const ocrLlmId = document.getElementById('app-extraction-ocr-llm')?.value || '';
        const entityLlmId = document.getElementById('app-entity-extraction-llm')?.value || '';
        const ocrCfgEl = document.getElementById('app-extraction-ocr-config');
        let ocrCfg = {};
        if (ocrCfgEl) {
          const raw = (ocrCfgEl.value || '').trim() || '{}';
          try {
            ocrCfg = JSON.parse(raw);
          } catch (_) {
            setExtractionSaveStatus('OCR config must be valid JSON.', true);
            if (btn) {
              btn.disabled = false;
              btn.textContent = prev || 'Save extraction';
            }
            return;
          }
        }
        if (ocrEnabled && !ocrLlmId) {
          setExtractionSaveStatus('Select a vision LLM before enabling OCR.', true);
          if (btn) {
            btn.disabled = false;
            btn.textContent = prev || 'Save extraction';
          }
          return;
        }
        const body = {
          extraction_mode: mode,
          extraction_max_bytes: maxBytes,
          extraction_ocr_enabled: ocrEnabled,
          extraction_ocr_config: ocrCfg,
          extraction_ocr_llm_id: ocrLlmId || null,
          entity_extraction_llm_id: entityLlmId || null,
        };
        try {
          const res = await fetch('/api/v1/app-settings', {
            method: 'PATCH',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          if (!res.ok) {
            const j = await res.json().catch(() => ({}));
            throw new Error(j.error || 'HTTP ' + res.status);
          }
          const d = await res.json();
          fillForm(d);
          loadExtractionCapabilities();
          setExtractionSaveStatus('Extraction saved.');
          setTimeout(() => setExtractionSaveStatus(''), 4000);
        } catch (e) {
          showError(e.message || String(e));
        } finally {
          if (btn) {
            btn.disabled = false;
            btn.textContent = prev || 'Save extraction';
          }
        }
      }

      function setS3SaveStatus(msg, isError) {
        const st = document.getElementById('app-settings-s3-save-status');
        if (!st) return;
        if (!msg) {
          st.classList.add('hidden');
          st.textContent = '';
          st.style.color = '';
          return;
        }
        st.textContent = msg;
        st.classList.remove('hidden');
        st.style.color = isError ? 'var(--danger)' : 'var(--success)';
      }

      async function saveS3Settings() {
        showError('');
        setS3SaveStatus('');
        const btn = document.getElementById('app-settings-s3-save');
        const prev = btn ? btn.textContent : '';
        if (btn) {
          btn.disabled = true;
          btn.textContent = 'Saving…';
        }
        try {
          const res = await fetch('/api/v1/app-settings', {
            method: 'PATCH',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              knowledge_s3_max_objects: readInt('app-knowledge-s3-max-objects', 10000, 1, 1000000),
              knowledge_s3_max_enqueue: readInt('app-knowledge-s3-max-enqueue', 5000, 1, 1000000),
              knowledge_s3_enqueue_batch: readInt('app-knowledge-s3-enqueue-batch', 100, 1, 10000),
              knowledge_ingest_max_pending: readInt('app-knowledge-ingest-max-pending', 2000, 1, 1000000),
            }),
          });
          if (!res.ok) {
            const j = await res.json().catch(() => ({}));
            throw new Error(j.error || 'HTTP ' + res.status);
          }
          const d = await res.json();
          fillForm(d);
          setS3SaveStatus('S3 limits saved.');
          setTimeout(() => setS3SaveStatus(''), 4000);
        } catch (e) {
          showError(e.message || String(e));
        } finally {
          if (btn) {
            btn.disabled = false;
            btn.textContent = prev || 'Save S3 limits';
          }
        }
      }

      document.getElementById('app-settings-save')?.addEventListener('click', saveSettings);
      document.getElementById('app-settings-s3-save')?.addEventListener('click', saveS3Settings);
      document.getElementById('app-settings-extraction-save')?.addEventListener('click', saveExtractionSettings);
      document.getElementById('app-settings-finops-save')?.addEventListener('click', saveFinops);
      document.getElementById('app-brand-avatar-upload')?.addEventListener('click', uploadAvatar);
      document.getElementById('app-brand-avatar-remove')?.addEventListener('click', removeAvatar);
      document.querySelectorAll('input[name="app-extraction-mode"]').forEach((r) => {
        r.addEventListener('change', () => {
          updateSettingsInternalHint(r.value);
          loadExtractionCapabilities();
        });
      });

      mountFinopsQuotas();
      loadSettings().then(loadExtractionCapabilities);
    })();
