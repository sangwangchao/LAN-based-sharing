// preview.js — 严格聚焦“文字类文档 + 图片”直接查看，Office 套件 / PDF / 音视频暂不支持预览
window.FilePreviewer = (() => {
  const IMAGE_EXTS = new Set(['jpg', 'jpeg', 'png', 'gif', 'webp', 'svg', 'bmp']);
  const TEXT_EXTS = new Set([
    'txt', 'md', 'markdown', 'json', 'yaml', 'yml', 'xml', 'ini', 'conf', 'cfg',
    'log', 'csv', 'tsv', 'sql', 'sh', 'bash', 'ps1', 'bat', 'go', 'js', 'mjs',
    'ts', 'tsx', 'jsx', 'kt', 'kts', 'java', 'py', 'c', 'h', 'cpp', 'hpp',
    'rs', 'rb', 'php', 'html', 'htm', 'css', 'scss', 'toml', 'env', 'gitignore', 'dockerfile'
  ]);
  const OFFICE_EXTS = new Set(['doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'odt', 'ods', 'odp']);
  const MAX_TEXT_PREVIEW_BYTES = 2 * 1024 * 1024; // 2MB

  function getExt(name) {
    const idx = name.lastIndexOf('.');
    if (idx < 0) return name.toLowerCase();
    return name.slice(idx + 1).toLowerCase();
  }

  function getPreviewType(name) {
    const ext = getExt(name);
    if (IMAGE_EXTS.has(ext)) return 'image';
    if (TEXT_EXTS.has(ext)) return 'text';
    if (OFFICE_EXTS.has(ext)) return 'office_unsupported';
    return 'unsupported';
  }

  function canDirectPreview(name) {
    const t = getPreviewType(name);
    return t === 'image' || t === 'text';
  }

  async function openPreview(item, siblingItems, openModalFn, downloadUrlFn, escapeHtmlFn) {
    const type = getPreviewType(item.name);
    const dlUrl = downloadUrlFn(item.path);

    if (type === 'image') {
      const images = (siblingItems || []).filter(f => !f.is_dir && getPreviewType(f.name) === 'image');
      let currentIdx = Math.max(0, images.findIndex(f => f.path === item.path));
      let scale = 1;
      let rotate = 0;

      const renderImage = () => {
        const cur = images[currentIdx] || item;
        const curUrl = downloadUrlFn(cur.path) + '&inline=1';
        const body = `
          <div class="preview-image-wrap">
            <div class="toolbar-left">
              <button class="btn btn-sm btn-secondary" id="imgZoomOut">➖ 缩小</button>
              <button class="btn btn-sm btn-secondary" id="imgZoomIn">➕ 放大</button>
              <button class="btn btn-sm btn-secondary" id="imgRotate">🔄 旋转</button>
              <button class="btn btn-sm btn-secondary" id="imgReset">重置</button>
              ${images.length > 1 ? `<button class="btn btn-sm btn-outline" id="imgPrev">◀ 上一张</button><button class="btn btn-sm btn-outline" id="imgNext">下一张 ▶</button><span class="file-subpath">${currentIdx + 1} / ${images.length}</span>` : ''}
            </div>
            <div class="preview-image-stage">
              <img id="previewImgEl" src="${curUrl}" alt="${escapeHtmlFn(cur.name)}" style="transform: scale(${scale}) rotate(${rotate}deg);" />
            </div>
          </div>`;
        openModalFn({
          title: `图片查看：${cur.name}`,
          large: true,
          body,
          footer: `<a class="btn btn-primary btn-sm" href="${downloadUrlFn(cur.path)}" download>⬇️ 下载原图</a><button class="btn btn-secondary btn-sm" data-close>关闭</button>`,
          onMount: () => {
            document.getElementById('imgZoomIn')?.addEventListener('click', () => { scale = Math.min(4, +(scale + 0.25).toFixed(2)); updateTransform(); });
            document.getElementById('imgZoomOut')?.addEventListener('click', () => { scale = Math.max(0.25, +(scale - 0.25).toFixed(2)); updateTransform(); });
            document.getElementById('imgRotate')?.addEventListener('click', () => { rotate = (rotate + 90) % 360; updateTransform(); });
            document.getElementById('imgReset')?.addEventListener('click', () => { scale = 1; rotate = 0; updateTransform(); });
            document.getElementById('imgPrev')?.addEventListener('click', () => { currentIdx = (currentIdx - 1 + images.length) % images.length; scale = 1; rotate = 0; renderImage(); });
            document.getElementById('imgNext')?.addEventListener('click', () => { currentIdx = (currentIdx + 1) % images.length; scale = 1; rotate = 0; renderImage(); });
          }
        });
      };
      const updateTransform = () => {
        const img = document.getElementById('previewImgEl');
        if (img) img.style.transform = `scale(${scale}) rotate(${rotate}deg)`;
      };
      renderImage();
      return;
    }

    if (type === 'text') {
      if (item.size > MAX_TEXT_PREVIEW_BYTES) {
        openModalFn({
          title: `文本查看：${item.name}`,
          body: `<div class="unsupported-box"><p>该文本文件体积超过 2MB（当前 ${(item.size / 1024 / 1024).toFixed(2)} MB），为避免浏览器卡顿请直接下载查看。</p></div>`,
          footer: `<a class="btn btn-primary btn-sm" href="${dlUrl}" download>⬇️ 下载文件</a><button class="btn btn-secondary btn-sm" data-close>关闭</button>`
        });
        return;
      }

      openModalFn({
        title: `文档查看：${item.name}`,
        large: true,
        body: `<div class="preview-text-box" id="previewTextBox">正在加载内容...</div>`,
        footer: `<button class="btn btn-outline btn-sm" id="btnCopyText">📋 复制全文</button><a class="btn btn-primary btn-sm" href="${dlUrl}" download>⬇️ 下载文件</a><button class="btn btn-secondary btn-sm" data-close>关闭</button>`
      });

      try {
        const resp = await fetch(dlUrl + '&inline=1', { credentials: 'same-origin' });
        if (!resp.ok) throw new Error('读取失败');
        const text = await resp.text();
        const box = document.getElementById('previewTextBox');
        if (box) box.textContent = text;
        document.getElementById('btnCopyText')?.addEventListener('click', async () => {
          try {
            await navigator.clipboard.writeText(text);
            window.showToast?.('已复制到剪贴板', 'success');
          } catch {
            window.showToast?.('复制失败，请手动选中复制', 'error');
          }
        });
      } catch (e) {
        const box = document.getElementById('previewTextBox');
        if (box) box.textContent = `加载文档失败：${e.message}`;
      }
      return;
    }

    const reason = type === 'office_unsupported'
      ? 'Office 套件文档（Word / Excel / PowerPoint）暂不支持在线预览，请下载到本地查看。'
      : '该文件格式暂不支持在线预览（当前仅支持文字类文档与图片直接查看），请下载到本地查看。';

    openModalFn({
      title: `文件信息：${item.name}`,
      body: `<div class="unsupported-box"><p>${escapeHtmlFn(reason)}</p></div>`,
      footer: `<a class="btn btn-primary btn-sm" href="${dlUrl}" download>⬇️ 立即下载</a><button class="btn btn-secondary btn-sm" data-close>关闭</button>`
    });
  }

  return { canDirectPreview, getPreviewType, openPreview };
})();
