// app.js — 前台文件浏览、动态 ACL 工具栏、白名单直删/永久删除、上传预检与全局同名提醒、配额条与标签检索
(() => {
  const state = {
    bootstrap: null,
    currentPath: '/',
    items: [],
    dirPerms: {},
    selectedPaths: new Set(),
    allTags: [],
    activeTagId: null,
    searchMode: false
  };

  function escapeHtml(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function formatBytes(bytes) {
    if (bytes === null || bytes === undefined) return '-';
    if (bytes === 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
    return `${(bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 2)} ${units[i]}`;
  }

  function formatTime(ts) {
    if (!ts) return '-';
    const d = new Date(ts);
    if (isNaN(d.getTime())) return ts;
    return d.toLocaleString('zh-CN', { hour12: false });
  }

  function showToast(msg, type = 'info') {
    const c = document.getElementById('toastContainer');
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.textContent = msg;
    c.appendChild(el);
    setTimeout(() => el.remove(), 3500);
  }
  window.showToast = showToast;
  window.escapeHtml = escapeHtml;
  window.formatBytes = formatBytes;
  window.formatTime = formatTime;

  async function apiFetch(url, options = {}) {
    const opts = {
      credentials: 'same-origin',
      headers: { ...(options.headers || {}) },
      ...options
    };
    if (opts.body && !(opts.body instanceof FormData) && typeof opts.body === 'object') {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(opts.body);
    }
    const resp = await fetch(url, opts);
    const ct = resp.headers.get('content-type') || '';
    const data = ct.includes('application/json') ? await resp.json() : await resp.text();
    if (!resp.ok) {
      const errMsg = (data && data.error) ? data.error : (typeof data === 'string' && data ? data : `请求失败 (${resp.status})`);
      throw new Error(errMsg);
    }
    return data;
  }
  window.apiFetch = apiFetch;

  function openModal({ title, body, footer = '', large = false, onMount = null }) {
    const backdrop = document.getElementById('modalBackdrop');
    const dialog = document.getElementById('modalDialog');
    dialog.classList.toggle('modal-lg', !!large);
    document.getElementById('modalTitle').textContent = title;
    document.getElementById('modalBody').innerHTML = body;
    document.getElementById('modalFooter').innerHTML = footer;
    backdrop.classList.remove('hidden');
    backdrop.querySelectorAll('[data-close]').forEach(btn => btn.addEventListener('click', closeModal));
    if (onMount) onMount();
  }
  function closeModal() {
    document.getElementById('modalBackdrop').classList.add('hidden');
  }
  window.openModal = openModal;
  window.closeModal = closeModal;

  document.getElementById('modalClose').addEventListener('click', closeModal);
  document.getElementById('modalBackdrop').addEventListener('click', (e) => {
    if (e.target.id === 'modalBackdrop') closeModal();
  });

  function downloadUrl(path) {
    return `/api/files/download?path=${encodeURIComponent(path)}`;
  }

  async function loadBootstrap() {
    const data = await apiFetch('/api/ext/bootstrap');
    state.bootstrap = data;

    // 品牌定制
    const title = data.settings?.site_title || '局域网文件共享系统';
    document.title = title;
    document.getElementById('brandTitle').textContent = title;
    const logoEl = document.getElementById('brandLogo');
    const iconEl = document.getElementById('brandIcon');
    if (data.settings?.site_logo_url) {
      logoEl.src = data.settings.site_logo_url;
      logoEl.classList.remove('hidden');
      iconEl.classList.add('hidden');
    } else {
      logoEl.classList.add('hidden');
      iconEl.classList.remove('hidden');
    }

    // 身份与白名单状态
    const wlBadge = document.getElementById('whitelistBadge');
    if (data.identity?.role === 'ip_whitelist') {
      wlBadge.classList.remove('hidden');
      wlBadge.title = data.identity.allow_permanent_delete
        ? `当前终端 (${data.identity.client_ip}) 在白名单内，支持直删及永久删除`
        : `当前终端 (${data.identity.client_ip}) 在白名单内，可直接删除可见目录文件`;
    } else {
      wlBadge.classList.add('hidden');
    }

    // 最新 Android 安装包入口
    const apkLink = document.getElementById('androidDownloadLink');
    if (data.latest_android_release) {
      apkLink.href = data.latest_android_release.download_url;
      apkLink.textContent = `📱 下载 Android v${data.latest_android_release.version_name}`;
      apkLink.classList.remove('hidden');
    } else {
      apkLink.classList.add('hidden');
    }

    // 管理员按钮与登录按钮
    const adminBtn = document.getElementById('adminToggleBtn');
    const authBtn = document.getElementById('authBtn');
    if (data.identity?.role === 'admin') {
      adminBtn.classList.remove('hidden');
      authBtn.textContent = `退出 (${data.identity.username})`;
    } else if (data.identity?.role === 'user') {
      adminBtn.classList.add('hidden');
      authBtn.textContent = `退出 (${data.identity.username})`;
    } else {
      adminBtn.classList.add('hidden');
      authBtn.textContent = '管理员登录';
    }
  }

  async function loadTags() {
    try {
      const res = await apiFetch('/api/ext/tags');
      state.allTags = res.tags || [];
      renderTagFilterBar();
    } catch {
      state.allTags = [];
    }
  }

  function renderTagFilterBar() {
    const bar = document.getElementById('tagFilterBar');
    if (!state.allTags.length) {
      bar.innerHTML = '';
      return;
    }
    bar.innerHTML = state.allTags.map(t => `
      <span class="tag-pill ${state.activeTagId === t.id ? 'active' : ''}"
            style="background:${escapeHtml(t.color || '#3b82f6')}"
            data-tag-id="${t.id}">#${escapeHtml(t.name)}</span>
    `).join('');
    bar.querySelectorAll('[data-tag-id]').forEach(el => {
      el.addEventListener('click', () => {
        const id = Number(el.dataset.tagId);
        if (state.activeTagId === id) {
          state.activeTagId = null;
          state.searchMode = false;
          loadDirectory(state.currentPath);
        } else {
          state.activeTagId = id;
          runSearch(document.getElementById('globalSearchInput').value.trim(), id);
        }
        renderTagFilterBar();
      });
    });
  }

  async function loadQuota(path) {
    const widget = document.getElementById('quotaWidget');
    try {
      const q = await apiFetch(`/api/ext/quota?path=${encodeURIComponent(path)}`);
      const limit = q.effective_limit_bytes || 0;
      const used = q.effective_used_bytes || 0;
      if (limit > 0) {
        widget.classList.remove('hidden');
        const pct = Math.min(100, (used / limit) * 100);
        document.getElementById('quotaLabel').textContent = `${formatBytes(used)} / ${formatBytes(limit)} (${pct.toFixed(1)}%)`;
        const fill = document.getElementById('quotaFill');
        fill.style.width = `${pct}%`;
        fill.className = 'quota-fill' + (pct >= 95 ? ' danger' : pct >= 85 ? ' warn' : '');
      } else {
        widget.classList.add('hidden');
      }
    } catch {
      widget.classList.add('hidden');
    }
  }

  function renderBreadcrumbs() {
    const nav = document.getElementById('breadcrumbs');
    const parts = state.currentPath.split('/').filter(Boolean);
    let html = `<span class="crumb" data-path="/">🏠 根目录</span>`;
    let acc = '';
    for (const p of parts) {
      acc += '/' + p;
      html += `<span class="crumb-sep">/</span><span class="crumb" data-path="${escapeHtml(acc)}">${escapeHtml(p)}</span>`;
    }
    nav.innerHTML = html;
    nav.querySelectorAll('.crumb').forEach(el => {
      el.addEventListener('click', () => {
        state.searchMode = false;
        state.activeTagId = null;
        renderTagFilterBar();
        loadDirectory(el.dataset.path);
      });
    });
  }

  function updateToolbarPermissions() {
    const p = state.dirPerms || {};
    document.getElementById('btnUpload').classList.toggle('hidden', !p.can_upload);
    document.getElementById('uploadDropBanner').classList.toggle('hidden', !p.can_upload);
    document.getElementById('btnNewFolder').classList.toggle('hidden', !p.can_create);
    document.getElementById('btnNewFile').classList.toggle('hidden', !p.can_create);
    document.getElementById('btnBatchDownload').classList.toggle('hidden', !p.can_download);
    document.getElementById('btnBatchDownload').disabled = state.selectedPaths.size === 0;
  }

  async function loadDirectory(path = '/') {
    state.currentPath = path;
    state.searchMode = false;
    state.selectedPaths.clear();
    document.getElementById('checkAll').checked = false;
    document.getElementById('searchBanner').classList.add('hidden');
    renderBreadcrumbs();

    const tbody = document.getElementById('fileTableBody');
    tbody.innerHTML = `<tr><td colspan="6" class="empty-cell">加载中...</td></tr>`;

    try {
      const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(path)}`);
      state.items = data.items || [];
      state.dirPerms = data.permissions || {};
      updateToolbarPermissions();
      renderFileRows(state.items, false);
      loadQuota(path);
    } catch (e) {
      tbody.innerHTML = `<tr><td colspan="6" class="empty-cell">${escapeHtml(e.message)}</td></tr>`;
    }
  }

  async function runSearch(keyword, tagId = null) {
    state.searchMode = true;
    state.selectedPaths.clear();
    const params = new URLSearchParams();
    if (keyword) params.set('q', keyword);
    if (tagId) params.set('tag_id', String(tagId));
    try {
      const data = await apiFetch(`/api/ext/search?${params.toString()}`);
      state.items = data.items || [];
      const banner = document.getElementById('searchBanner');
      banner.classList.remove('hidden');
      document.getElementById('searchBannerText').textContent = `检索结果：共找到 ${state.items.length} 项（已按当前权限自动过滤）`;
      renderFileRows(state.items, true);
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  function renderFileRows(items, showFullPath) {
    const tbody = document.getElementById('fileTableBody');
    if (!items.length) {
      tbody.innerHTML = `<tr><td colspan="6" class="empty-cell">当前目录暂无可见文件</td></tr>`;
      return;
    }

    tbody.innerHTML = items.map((item, idx) => {
      const perms = item.permissions || state.dirPerms || {};
      const icon = item.is_dir ? '📁' : (window.FilePreviewer.getPreviewType(item.name) === 'image' ? '🖼️' : window.FilePreviewer.getPreviewType(item.name) === 'text' ? '📝' : '📄');
      const tagsHtml = (item.tags || []).map(t => `<span class="tag-pill" style="background:${escapeHtml(t.color || '#3b82f6')}">${escapeHtml(t.name)}</span>`).join(' ');
      const noteHtml = item.note ? `<div class="note-snippet" title="${escapeHtml(item.note)}">💬 ${escapeHtml(item.note)}</div>` : '';
      const canEditMeta = perms.can_upload || perms.can_create || perms.can_rename || state.bootstrap?.identity?.role === 'admin';

      return `<tr data-idx="${idx}">
        <td class="col-check"><input type="checkbox" class="row-check" data-path="${escapeHtml(item.path)}" /></td>
        <td>
          <div class="file-name-cell">
            <span>${icon}</span>
            <div>
              <span class="file-link" data-open="${idx}">${escapeHtml(item.name)}</span>
              ${showFullPath ? `<div class="file-subpath">${escapeHtml(item.path)}</div>` : ''}
            </div>
          </div>
        </td>
        <td class="col-tags">${tagsHtml}${noteHtml}</td>
        <td class="col-size">${item.is_dir ? '-' : formatBytes(item.size)}</td>
        <td class="col-time">${formatTime(item.mod_time)}</td>
        <td class="col-actions">
          <div class="row-actions">
            ${!item.is_dir && perms.can_download ? `<button class="icon-btn" data-preview="${idx}">${window.FilePreviewer.canDirectPreview(item.name) ? '👁️ 查看' : 'ℹ️ 详情'}</button>` : ''}
            ${!item.is_dir && perms.can_download ? `<a class="icon-btn" href="${downloadUrl(item.path)}" download>⬇️</a>` : ''}
            ${canEditMeta ? `<button class="icon-btn" data-meta="${idx}" title="备注与标签">🏷️</button>` : ''}
            ${perms.can_rename ? `<button class="icon-btn" data-rename="${idx}" title="重命名">✏️</button>` : ''}
            ${perms.can_delete ? `<button class="icon-btn danger" data-delete="${idx}" title="删除">🗑️</button>` : ''}
          </div>
        </td>
      </tr>`;
    }).join('');

    tbody.querySelectorAll('.row-check').forEach(chk => {
      chk.addEventListener('change', () => {
        if (chk.checked) state.selectedPaths.add(chk.dataset.path);
        else state.selectedPaths.delete(chk.dataset.path);
        document.getElementById('btnBatchDownload').disabled = state.selectedPaths.size === 0;
      });
    });

    tbody.querySelectorAll('[data-open]').forEach(el => {
      el.addEventListener('click', () => {
        const item = state.items[Number(el.dataset.open)];
        if (item.is_dir) {
          loadDirectory(item.path);
        } else if ((item.permissions || state.dirPerms).can_download) {
          window.FilePreviewer.openPreview(item, state.items, openModal, downloadUrl, escapeHtml);
        }
      });
    });

    tbody.querySelectorAll('[data-preview]').forEach(el => {
      el.addEventListener('click', () => {
        const item = state.items[Number(el.dataset.preview)];
        window.FilePreviewer.openPreview(item, state.items, openModal, downloadUrl, escapeHtml);
      });
    });

    tbody.querySelectorAll('[data-meta]').forEach(el => {
      el.addEventListener('click', () => openMetadataModal(state.items[Number(el.dataset.meta)]));
    });

    tbody.querySelectorAll('[data-rename]').forEach(el => {
      el.addEventListener('click', () => openRenameModal(state.items[Number(el.dataset.rename)]));
    });

    tbody.querySelectorAll('[data-delete]').forEach(el => {
      el.addEventListener('click', () => openDeleteModal(state.items[Number(el.dataset.delete)]));
    });
  }

  // ---- 上传预检 + 同目录冲突 + 全局同名提醒 ----
  async function handleFilesSelected(fileList) {
    const files = Array.from(fileList || []);
    if (!files.length) return;

    try {
      const preflight = await apiFetch('/api/ext/upload-preflight', {
        method: 'POST',
        body: {
          dir_path: state.currentPath,
          files: files.map(f => ({ name: f.name, size: f.size }))
        }
      });

      if (!preflight.allowed) {
        showToast(preflight.reason || '当前目录不允许上传或超出配额', 'error');
        return;
      }

      const items = preflight.results || [];
      const blocked = items.filter(r => r.rejected);
      if (blocked.length) {
        showToast(`以下文件被策略拦截：${blocked.map(b => `${b.name}(${b.reject_reason})`).join('；')}`, 'error');
      }
      const validFiles = [];
      items.forEach((r, idx) => {
        if (!r.rejected) validFiles.push({ file: files[idx], info: r });
      });
      if (!validFiles.length) return;

      const needsDecision = validFiles.some(v =>
        v.info.same_dir_conflict ||
        (v.info.global_duplicates && (v.info.global_duplicates.visible_paths?.length > 0 || v.info.global_duplicates.restricted_match_count > 0))
      );

      if (!needsDecision) {
        await executeUploadQueue(validFiles.map(v => ({ file: v.file, strategy: 'normal' })));
        return;
      }

      openUploadDecisionModal(validFiles, !!preflight.can_overwrite);
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  function openUploadDecisionModal(validFiles, canOverwrite) {
    const rows = validFiles.map((v, idx) => {
      const info = v.info;
      const g = info.global_duplicates;
      let warnHtml = '';
      if (info.same_dir_conflict) {
        warnHtml += `<div class="alert-box alert-warn">同目录已存在同名文件 <b>${escapeHtml(v.file.name)}</b></div>`;
      }
      if (g && ((g.visible_paths && g.visible_paths.length) || g.restricted_match_count > 0)) {
        const pathList = (g.visible_paths || []).map(p => `<code>${escapeHtml(p)}</code>`).join('、');
        const restrictedNote = g.restricted_match_count > 0 ? `（另在 ${g.restricted_match_count} 个受限目录存在同名文件）` : '';
        warnHtml += `<div class="alert-box alert-warn">🔍 全局同名提醒：仓库其他位置已存在同名文件 ${pathList} ${restrictedNote}</div>`;
      }

      const defaultStrategy = info.same_dir_conflict ? 'rename' : 'continue';
      return `<div class="card">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:6px;">
          <strong>${escapeHtml(v.file.name)}</strong>
          <span class="file-subpath">${formatBytes(v.file.size)}</span>
        </div>
        ${warnHtml}
        <div class="form-field">
          <label>处理方式</label>
          <select class="upload-strategy-select" data-idx="${idx}">
            ${info.same_dir_conflict ? `
              <option value="rename" ${defaultStrategy === 'rename' ? 'selected' : ''}>自动重命名（防覆盖）</option>
              <option value="skip">跳过此文件</option>
              <option value="overwrite" ${canOverwrite ? '' : 'disabled'}>覆盖原文件${canOverwrite ? '' : '（无覆盖权限）'}</option>
            ` : `
              <option value="continue" selected>继续上传（保留原名）</option>
              <option value="rename">自动重命名上传</option>
              <option value="skip">取消此文件</option>
            `}
          </select>
        </div>
      </div>`;
    }).join('');

    openModal({
      title: '上传确认（冲突 / 全局同名提醒）',
      large: true,
      body: `<p class="file-subpath">请确认以下文件的上传处理方式：</p>${rows}`,
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消全部</button><button class="btn btn-primary btn-sm" id="btnConfirmUpload">开始上传</button>`,
      onMount: () => {
        document.getElementById('btnConfirmUpload').addEventListener('click', async () => {
          const selects = document.querySelectorAll('.upload-strategy-select');
          const plan = [];
          selects.forEach(sel => {
            const idx = Number(sel.dataset.idx);
            const strategy = sel.value;
            if (strategy !== 'skip') {
              plan.push({ file: validFiles[idx].file, strategy });
            }
          });
          closeModal();
          if (plan.length) await executeUploadQueue(plan);
        });
      }
    });
  }

  async function executeUploadQueue(plan) {
    const panel = document.getElementById('uploadProgressPanel');
    const titleEl = document.getElementById('uploadProgressTitle');
    const pctEl = document.getElementById('uploadProgressPct');
    const barEl = document.getElementById('uploadProgressBar');
    panel.classList.remove('hidden');

    let okCount = 0;
    for (let i = 0; i < plan.length; i++) {
      const { file, strategy } = plan[i];
      titleEl.textContent = `正在上传 (${i + 1}/${plan.length})：${file.name}`;
      const fd = new FormData();
      fd.append('path', state.currentPath);
      fd.append('conflict', strategy === 'continue' ? 'normal' : strategy);
      fd.append('file', file);

      try {
        await new Promise((resolve, reject) => {
          const xhr = new XMLHttpRequest();
          xhr.open('POST', '/api/files/upload', true);
          xhr.withCredentials = true;
          xhr.upload.onprogress = (ev) => {
            if (ev.lengthComputable) {
              const pct = Math.round((ev.loaded / ev.total) * 100);
              pctEl.textContent = `${pct}%`;
              barEl.style.width = `${pct}%`;
            }
          };
          xhr.onload = () => {
            if (xhr.status >= 200 && xhr.status < 300) resolve();
            else {
              let msg = `上传失败 (${xhr.status})`;
              try { msg = JSON.parse(xhr.responseText).error || msg; } catch {}
              reject(new Error(msg));
            }
          };
          xhr.onerror = () => reject(new Error('网络错误'));
          xhr.send(fd);
        });
        okCount++;
      } catch (e) {
        showToast(`${file.name} 上传失败：${e.message}`, 'error');
      }
    }

    panel.classList.add('hidden');
    if (okCount > 0) {
      showToast(`成功上传 ${okCount} 个文件`, 'success');
      loadDirectory(state.currentPath);
    }
  }

  // ---- 删除（含白名单/管理员永久删除二次确认） ----
  function openDeleteModal(item) {
    const canPerm = !!(state.bootstrap?.identity?.allow_permanent_delete || state.bootstrap?.identity?.role === 'admin');
    const body = `
      <p>确认删除 <strong>${escapeHtml(item.name)}</strong> 吗？</p>
      <p class="file-subpath">默认会移入系统回收站（仅管理员可还原）。</p>
      ${canPerm ? `
        <div class="alert-box alert-danger">
          <label style="display:flex;align-items:center;gap:8px;cursor:pointer;">
            <input type="checkbox" id="chkPermanentDelete" />
            <span><strong>跳过回收站永久物理删除（不可恢复）</strong></span>
          </label>
        </div>
      ` : ''}
    `;
    openModal({
      title: '确认删除',
      body,
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消</button><button class="btn btn-danger btn-sm" id="btnDoDelete">确认删除</button>`,
      onMount: () => {
        document.getElementById('btnDoDelete').addEventListener('click', async () => {
          const perm = !!document.getElementById('chkPermanentDelete')?.checked;
          if (perm && !confirm(`再次确认：永久物理删除 "${item.name}" 后无法从回收站恢复！是否继续？`)) {
            return;
          }
          try {
            await apiFetch('/api/files/delete', {
              method: 'POST',
              body: { path: item.path, permanent: perm }
            });
            closeModal();
            showToast(perm ? '已永久删除' : '已移入回收站', 'success');
            loadDirectory(state.currentPath);
          } catch (e) {
            showToast(e.message, 'error');
          }
        });
      }
    });
  }

  // ---- 重命名（触发全局同名检查） ----
  function openRenameModal(item) {
    openModal({
      title: '重命名',
      body: `
        <div class="form-field">
          <label>新名称</label>
          <input id="renameInput" type="text" value="${escapeHtml(item.name)}" />
        </div>
        <div id="renameDupWarn"></div>
      `,
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消</button><button class="btn btn-primary btn-sm" id="btnDoRename">保存</button>`,
      onMount: () => {
        let confirmedDupName = null;
        document.getElementById('btnDoRename').addEventListener('click', async () => {
          const newName = document.getElementById('renameInput').value.trim();
          if (!newName || newName === item.name) { closeModal(); return; }

          if (state.bootstrap?.settings?.global_dup_filename_check_enabled && confirmedDupName !== newName) {
            try {
              const dup = await apiFetch('/api/ext/global-duplicate-check', {
                method: 'POST',
                body: { filename: newName, exclude_path: item.path }
              });
              if (dup.has_duplicate) {
                confirmedDupName = newName;
                const paths = (dup.visible_paths || []).map(p => `<code>${escapeHtml(p)}</code>`).join('、');
                const restricted = dup.restricted_match_count > 0 ? `（另在 ${dup.restricted_match_count} 个受限目录存在同名文件）` : '';
                document.getElementById('renameDupWarn').innerHTML = `
                  <div class="alert-box alert-warn">🔍 全局同名提醒：仓库其他位置已存在同名文件 ${paths} ${restricted}。再次点击“保存”可继续重命名，或请修改名称。</div>`;
                return;
              }
            } catch {}
          }

          try {
            await apiFetch('/api/files/rename', {
              method: 'POST',
              body: { path: item.path, new_name: newName }
            });
            closeModal();
            showToast('重命名成功', 'success');
            loadDirectory(state.currentPath);
          } catch (e) {
            showToast(e.message, 'error');
          }
        });
      }
    });
  }

  // ---- 新建文件夹 / 新建文本 ----
  function openCreateModal(isDir) {
    openModal({
      title: isDir ? '新建文件夹' : '新建文本文件',
      body: `
        <div class="form-field">
          <label>${isDir ? '文件夹名称' : '文件名称（如 notes.txt）'}</label>
          <input id="createNameInput" type="text" placeholder="${isDir ? '输入文件夹名称' : '例如：说明.txt'}" />
        </div>
        ${isDir ? '' : `<div class="form-field"><label>初始内容（可选）</label><textarea id="createContentInput" rows="6"></textarea></div>`}
        <div id="createDupWarn"></div>
      `,
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消</button><button class="btn btn-primary btn-sm" id="btnDoCreate">创建</button>`,
      onMount: () => {
        let confirmedDupName = null;
        document.getElementById('btnDoCreate').addEventListener('click', async () => {
          const name = document.getElementById('createNameInput').value.trim();
          if (!name) return showToast('请输入名称', 'error');

          if (!isDir && state.bootstrap?.settings?.global_dup_filename_check_enabled && confirmedDupName !== name) {
            try {
              const dup = await apiFetch('/api/ext/global-duplicate-check', {
                method: 'POST',
                body: { filename: name }
              });
              if (dup.has_duplicate) {
                confirmedDupName = name;
                const paths = (dup.visible_paths || []).map(p => `<code>${escapeHtml(p)}</code>`).join('、');
                const restricted = dup.restricted_match_count > 0 ? `（另在 ${dup.restricted_match_count} 个受限目录存在同名文件）` : '';
                document.getElementById('createDupWarn').innerHTML = `
                  <div class="alert-box alert-warn">🔍 全局同名提醒：仓库其他位置已存在同名文件 ${paths} ${restricted}。再次点击“创建”可继续创建。</div>`;
                return;
              }
            } catch {}
          }

          try {
            await apiFetch('/api/files/create', {
              method: 'POST',
              body: {
                dir_path: state.currentPath,
                name,
                is_dir: isDir,
                content: isDir ? '' : (document.getElementById('createContentInput')?.value || '')
              }
            });
            closeModal();
            showToast('创建成功', 'success');
            loadDirectory(state.currentPath);
          } catch (e) {
            showToast(e.message, 'error');
          }
        });
      }
    });
  }

  // ---- 文件备注与标签 ----
  function openMetadataModal(item) {
    const selectedTagIds = new Set((item.tags || []).map(t => t.id));
    const renderBody = () => `
      <div class="form-field">
        <label>文件备注</label>
        <textarea id="metaNoteInput" rows="3" placeholder="输入文件说明或归档备注...">${escapeHtml(item.note || '')}</textarea>
      </div>
      <div class="form-field" style="margin-top:10px;">
        <label>选择标签</label>
        <div class="checkbox-group" id="metaTagChoices">
          ${state.allTags.map(t => `
            <label>
              <input type="checkbox" value="${t.id}" ${selectedTagIds.has(t.id) ? 'checked' : ''} />
              <span class="tag-pill" style="background:${escapeHtml(t.color || '#3b82f6')}">${escapeHtml(t.name)}</span>
            </label>
          `).join('') || '<span class="file-subpath">暂无标签，可在下方新建</span>'}
        </div>
      </div>
      <div class="form-grid" style="margin-top:10px;">
        <div class="form-field"><label>新建标签名</label><input id="newTagName" placeholder="如：财务 / 归档" /></div>
        <div class="form-field"><label>标签颜色</label><input id="newTagColor" type="color" value="#2563eb" /></div>
      </div>
      <button class="btn btn-outline btn-sm" id="btnCreateTag">+ 创建并勾选标签</button>
    `;

    openModal({
      title: `备注与标签：${item.name}`,
      body: renderBody(),
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消</button><button class="btn btn-primary btn-sm" id="btnSaveMeta">保存</button>`,
      onMount: () => {
        document.getElementById('btnCreateTag').addEventListener('click', async () => {
          const name = document.getElementById('newTagName').value.trim();
          const color = document.getElementById('newTagColor').value;
          if (!name) return showToast('请输入标签名', 'error');
          try {
            const created = await apiFetch('/api/ext/tags', { method: 'POST', body: { name, color } });
            await loadTags();
            selectedTagIds.add(created.id);
            openMetadataModal({ ...item, note: document.getElementById('metaNoteInput').value, tags: state.allTags.filter(t => selectedTagIds.has(t.id)) });
          } catch (e) {
            showToast(e.message, 'error');
          }
        });

        document.getElementById('btnSaveMeta').addEventListener('click', async () => {
          const note = document.getElementById('metaNoteInput').value;
          const tagIds = Array.from(document.querySelectorAll('#metaTagChoices input:checked')).map(el => Number(el.value));
          try {
            await apiFetch('/api/ext/file-metadata', {
              method: 'PUT',
              body: { path: item.path, note, tag_ids: tagIds }
            });
            closeModal();
            showToast('备注与标签已保存', 'success');
            loadDirectory(state.currentPath);
          } catch (e) {
            showToast(e.message, 'error');
          }
        });
      }
    });
  }

  // ---- 登录弹窗 ----
  function openLoginModal() {
    openModal({
      title: '管理员登录',
      body: `
        <div class="form-field"><label>用户名</label><input id="loginUser" type="text" value="admin" autocomplete="username" /></div>
        <div class="form-field" style="margin-top:10px;"><label>密码</label><input id="loginPass" type="password" autocomplete="current-password" /></div>
      `,
      footer: `<button class="btn btn-secondary btn-sm" data-close>取消</button><button class="btn btn-primary btn-sm" id="btnDoLogin">登录</button>`,
      onMount: () => {
        const doLogin = async () => {
          try {
            await apiFetch('/api/ext/auth/login', {
              method: 'POST',
              body: {
                username: document.getElementById('loginUser').value.trim(),
                password: document.getElementById('loginPass').value,
                client_type: 'web'
              }
            });
            closeModal();
            showToast('登录成功', 'success');
            await loadBootstrap();
            await loadDirectory(state.currentPath);
          } catch (e) {
            showToast(e.message, 'error');
          }
        };
        document.getElementById('btnDoLogin').addEventListener('click', doLogin);
        document.getElementById('loginPass').addEventListener('keydown', (e) => { if (e.key === 'Enter') doLogin(); });
      }
    });
  }

  // ---- 事件绑定 ----
  document.getElementById('brandHome').addEventListener('click', () => {
    document.getElementById('adminView').classList.add('hidden');
    document.getElementById('fileView').classList.remove('hidden');
    loadDirectory('/');
  });

  document.getElementById('authBtn').addEventListener('click', async () => {
    const role = state.bootstrap?.identity?.role;
    if (role === 'admin' || role === 'user') {
      await apiFetch('/api/ext/auth/logout', { method: 'POST' });
      document.getElementById('adminView').classList.add('hidden');
      document.getElementById('fileView').classList.remove('hidden');
      showToast('已退出登录', 'success');
      await loadBootstrap();
      await loadDirectory('/');
    } else {
      openLoginModal();
    }
  });

  document.getElementById('adminToggleBtn').addEventListener('click', () => {
    document.getElementById('fileView').classList.add('hidden');
    document.getElementById('adminView').classList.remove('hidden');
    window.AdminConsole.open('acl', state.bootstrap);
  });

  document.getElementById('btnBackToFiles').addEventListener('click', async () => {
    document.getElementById('adminView').classList.add('hidden');
    document.getElementById('fileView').classList.remove('hidden');
    await loadBootstrap();
    await loadDirectory(state.currentPath);
  });

  document.getElementById('btnUpload').addEventListener('click', () => document.getElementById('fileInput').click());
  document.getElementById('btnBannerUpload').addEventListener('click', (e) => {
    e.stopPropagation();
    document.getElementById('fileInput').click();
  });
  const uploadBanner = document.getElementById('uploadDropBanner');
  uploadBanner.addEventListener('click', () => {
    if (state.dirPerms?.can_upload) document.getElementById('fileInput').click();
  });
  ['dragenter', 'dragover'].forEach(ev => {
    uploadBanner.addEventListener(ev, (e) => {
      e.preventDefault();
      if (state.dirPerms?.can_upload) uploadBanner.classList.add('drag-over');
    });
  });
  ['dragleave', 'drop'].forEach(ev => {
    uploadBanner.addEventListener(ev, (e) => {
      e.preventDefault();
      uploadBanner.classList.remove('drag-over');
    });
  });
  uploadBanner.addEventListener('drop', (e) => {
    if (!state.dirPerms?.can_upload) return;
    if (e.dataTransfer?.files?.length) handleFilesSelected(e.dataTransfer.files);
  });
  document.getElementById('fileInput').addEventListener('change', (e) => {
    handleFilesSelected(e.target.files);
    e.target.value = '';
  });
  document.getElementById('btnNewFolder').addEventListener('click', () => openCreateModal(true));
  document.getElementById('btnNewFile').addEventListener('click', () => openCreateModal(false));
  document.getElementById('btnRefresh').addEventListener('click', () => loadDirectory(state.currentPath));
  document.getElementById('btnBatchDownload').addEventListener('click', () => {
    const paths = Array.from(state.selectedPaths);
    if (!paths.length) return;
    const form = document.createElement('form');
    form.method = 'POST';
    form.action = '/api/files/batch-download';
    const inp = document.createElement('input');
    inp.type = 'hidden';
    inp.name = 'paths';
    inp.value = JSON.stringify(paths);
    form.appendChild(inp);
    document.body.appendChild(form);
    form.submit();
    form.remove();
  });

  document.getElementById('checkAll').addEventListener('change', (e) => {
    const checked = e.target.checked;
    document.querySelectorAll('.row-check').forEach(chk => {
      chk.checked = checked;
      if (checked) state.selectedPaths.add(chk.dataset.path);
      else state.selectedPaths.delete(chk.dataset.path);
    });
    document.getElementById('btnBatchDownload').disabled = state.selectedPaths.size === 0;
  });

  document.getElementById('globalSearchBtn').addEventListener('click', () => {
    const q = document.getElementById('globalSearchInput').value.trim();
    if (!q && !state.activeTagId) return loadDirectory(state.currentPath);
    runSearch(q, state.activeTagId);
  });
  document.getElementById('globalSearchInput').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') document.getElementById('globalSearchBtn').click();
  });
  document.getElementById('btnClearSearch').addEventListener('click', () => {
    document.getElementById('globalSearchInput').value = '';
    state.activeTagId = null;
    renderTagFilterBar();
    loadDirectory(state.currentPath);
  });

  // 拖拽上传
  const dropZone = document.getElementById('dropZone');
  const dropOverlay = document.getElementById('dropOverlay');
  ['dragenter', 'dragover'].forEach(ev => {
    dropZone.addEventListener(ev, (e) => {
      e.preventDefault();
      if (state.dirPerms?.can_upload) dropOverlay.classList.remove('hidden');
    });
  });
  ['dragleave', 'drop'].forEach(ev => {
    dropZone.addEventListener(ev, (e) => {
      e.preventDefault();
      dropOverlay.classList.add('hidden');
    });
  });
  dropZone.addEventListener('drop', (e) => {
    if (!state.dirPerms?.can_upload) return;
    if (e.dataTransfer?.files?.length) handleFilesSelected(e.dataTransfer.files);
  });

  // 启动初始化
  (async function init() {
    try {
      await loadBootstrap();
      await loadTags();
      await loadDirectory('/');
    } catch (e) {
      showToast(`初始化失败：${e.message}`, 'error');
    }
  })();
})();
