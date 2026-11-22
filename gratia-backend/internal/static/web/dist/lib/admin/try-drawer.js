/* Shared Try drawer helpers (agent editor + models list). */
(function () {
  function attachmentURL(att) {
    if (!att) return '';
    return att.download_url || att.url || (att.id ? '/api/v1/playground/attachments/' + att.id : '');
  }

  function isImageAtt(att) {
    if (!att) return false;
    const ct = String(att.content_type || att.contentType || att.type || '').toLowerCase();
    if (ct.startsWith('image/')) return true;
    const name = String(att.file_name || att.fileName || att.name || '').toLowerCase();
    return /\.(png|jpe?g|webp|gif)$/.test(name);
  }

  function messageAttachments(m) {
    return (m && (m.attachments || m.Attachments)) || [];
  }

  async function uploadSessionImage(sessionId, file, t) {
    const notify = (msg, type) => {
      if (window.gmToast) window.gmToast({ message: msg, type: type || 'warning', duration: 4000 });
    };
    if (!sessionId) {
      notify(t ? t('agentEdit.tryStartFailed', 'Could not start try session.') : 'No session', 'warning');
      return null;
    }
    if (!file || !file.type || !file.type.startsWith('image/')) {
      notify(
        t ? t('playground.imagesOnly', 'Only images are supported (PNG, JPEG, WebP, GIF).') : 'Images only',
        'warning',
      );
      return null;
    }
    const fd = new FormData();
    fd.append('file', file, file.name || 'image');
    const res = await fetch('/api/v1/playground/sessions/' + sessionId + '/attachments', {
      method: 'POST',
      credentials: 'include',
      body: fd,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      notify(data.error || (t ? t('playground.attachFailed', 'Could not attach image.') : 'Attach failed'), 'error');
      return null;
    }
    const id = data.id || data.attachment_id || '';
    if (!id) {
      notify(t ? t('playground.attachFailed', 'Could not attach image.') : 'Attach failed', 'error');
      return null;
    }
    return {
      id,
      name: data.file_name || data.fileName || file.name || 'image',
      type: data.content_type || data.contentType || file.type,
      download_url: data.download_url || data.url || '/api/v1/playground/attachments/' + id,
      preview: URL.createObjectURL(file),
    };
  }

  window.gmTryDrawer = {
    attachmentURL,
    isImageAtt,
    messageAttachments,
    uploadSessionImage,
  };
})();
