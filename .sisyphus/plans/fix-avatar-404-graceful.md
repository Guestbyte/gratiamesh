# Fix: Gracefully hide avatar on 404 (frontend-only)

## TL;DR

When no branding avatar exists (or avatar blob is missing/stale in storage), the frontend still receives `avatar_url: "/api/v1/branding/avatar"` from the branding endpoint. It then sets `<img src>` to this URL, causing a 404 in the browser console on every admin page load.

**Fix**: Add `img.onerror` handlers in `BaseLayout.astro` and `LoginLayout.astro` to gracefully hide the avatar image when it fails to load.

**No backend changes.** Pure frontend graceful degradation.

## Problem

- Backend: `GET /api/v1/branding` returns `{ avatar_url: "/api/v1/branding/avatar", ... }` when `system_avatar_mime` is set in DB, even if the actual blob/file is missing (e.g., after Docker restart with MinIO volume loss).
- Frontend: Receives `avatar_url`, sets `<img src>`, browser fetches it → 404 in console.

## Files to Modify

### 1. `frontend/src/layouts/BaseLayout.astro` (line ~141)

**Before:**
```astro
              img.src = brandingApi(d.avatar_url) + "?t=" + Date.now();
              img.hidden = false;
```

**After:**
```astro
              img.onerror = function() { img.removeAttribute("src"); img.hidden = true; };
              img.src = brandingApi(d.avatar_url) + "?t=" + Date.now();
              img.hidden = false;
```

### 2. `frontend/src/layouts/LoginLayout.astro` (line ~84)

**Before:**
```astro
              img.src = brandingApi(d.avatar_url) + "?t=" + Date.now();
              img.hidden = false;
```

**After:**
```astro
              img.onerror = function() { img.removeAttribute("src"); img.hidden = true; };
              img.src = brandingApi(d.avatar_url) + "?t=" + Date.now();
              img.hidden = false;
```

## Verification

1. Start the dev stack: `make dev`
2. Ensure no avatar is uploaded (or clear it via Settings → Branding → Remove avatar)
3. Open admin console in browser
4. Open browser DevTools → Console
5. Confirm: **no** `404 (Not Found)` errors for `/api/v1/branding/avatar`
6. Confirm: the avatar image area is hidden (no broken image icon)

## Commit

```
fix(frontend): gracefully hide branding avatar on 404

Adds img.onerror handler in BaseLayout and LoginLayout to hide
the avatar image when the backend returns 404 (no avatar uploaded
or avatar blob missing in storage).

frontend/src/layouts/BaseLayout.astro
frontend/src/layouts/LoginLayout.astro
```
