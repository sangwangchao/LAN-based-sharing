// admin.js — 7 大 Tab 管理员控制台（ACL / IP 白名单 / 回收站 / 审计日志 / 上传与配额 / Android 版本发布 / 系统设置与维护）
window.AdminConsole = (() => {
  let currentBootstrap = null;
  let currentTab = 'acl';

  function bindTabs() {
    document.querySelectorAll('#adminTabs .tab-btn').forEach(btn => {
      btn.onclick = () => {
        currentTab = btn.dataset.tab;
        document.querySelectorAll('#adminTabs .tab-btn').forEach(b => b.classList.toggle('active', b === btn));
        renderTab(currentTab);
      };
    });
  }

  function open(tab, bootstrap) {
    currentBootstrap = bootstrap;
    currentTab = tab || 'acl';
    bindTabs();
    document.querySelectorAll('#adminTabs .tab-btn').forEach(b => b.classList.toggle('active', b.dataset.tab === currentTab));
    renderTab(currentTab);
  }

  async function renderTab(tab) {
    const panel = document.getElementById('adminTabContent');
    panel.innerHTML = '<p class="file-subpath">正在加载...</p>';
    try {
      if (tab === 'acl') await renderACLTab(panel);
      else if (tab === 'whitelist') await renderWhitelistTab(panel);
      else if (tab === 'trash') await renderTrashTab(panel);
      else if (tab === 'audit') await renderAuditTab(panel);
      else if (tab === 'policy') await renderPolicyTab(panel);
      else if (tab === 'releases') await renderReleasesTab(panel);
      else if (tab === 'settings') await renderSettingsTab(panel);
    } catch (e) {
      panel.innerHTML = `<div class="alert-box alert-danger">加载失败：${window.escapeHtml(e.message)}</div>`;
    }
  }

  // 1. 目录权限 (ACL)
  async function renderACLTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/acl');
    const rules = data.rules || [];
    panel.innerHTML = `
      <div class="card">
        <h4>新增 / 更新目录权限规则</h4>
        <div class="form-grid">
          <div class="form-field"><label>主体类型</label>
            <select id="aclSubjectType"><option value="guest">游客 (guest)</option><option value="user">登录普通用户 (user)</option></select>
          </div>
          <div class="form-field"><label>主体标识（游客留空或填 *）</label><input id="aclSubjectId" value="*" /></div>
          <div class="form-field"><label>目录路径前缀（以 / 开头）</label><input id="aclPath" placeholder="/public 或 /dropzone" value="/public" /></div>
        </div>
        <div class="checkbox-group">
          <label><input type="checkbox" id="aclRead" checked /> 查看</label>
          <label><input type="checkbox" id="aclDownload" checked /> 下载/查看内容</label>
          <label><input type="checkbox" id="aclUpload" /> 上传</label>
          <label><input type="checkbox" id="aclCreate" /> 新建</label>
          <label><input type="checkbox" id="aclOverwrite" /> 覆盖同名</label>
          <label><input type="checkbox" id="aclRename" /> 重命名/移动</label>
          <label><input type="checkbox" id="aclDelete" /> 删除</label>
        </div>
        <button class="btn btn-primary btn-sm" id="btnSaveACL">保存 ACL 规则</button>
      </div>

      <div class="card">
        <h4>权限生效模拟测试</h4>
        <div class="toolbar-left">
          <input id="simPath" placeholder="/dropzone/test.txt" style="padding:7px 10px;border:1px solid var(--border);border-radius:8px;min-width:240px;" />
          <input id="simIP" placeholder="可选模拟 IP（如 192.168.1.50）" style="padding:7px 10px;border:1px solid var(--border);border-radius:8px;min-width:200px;" />
          <button class="btn btn-secondary btn-sm" id="btnSimACL">测试游客权限</button>
        </div>
        <div id="simResult" class="file-subpath" style="margin-top:8px;"></div>
      </div>

      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>主体</th><th>目录前缀</th><th>权限</th><th>操作</th></tr></thead>
          <tbody>
            ${rules.map(r => `<tr>
              <td>${window.escapeHtml(r.subject_type)}:${window.escapeHtml(r.subject_id)}</td>
              <td><code>${window.escapeHtml(r.path_prefix)}</code></td>
              <td>${[
                r.can_read && '查', r.can_download && '下', r.can_upload && '传',
                r.can_create && '建', r.can_overwrite && '覆', r.can_rename && '改', r.can_delete && '删'
              ].filter(Boolean).join(' / ') || '全部拒绝'}</td>
              <td><button class="icon-btn danger" data-del-acl="${r.id}">删除</button></td>
            </tr>`).join('') || '<tr><td colspan="4" class="empty-cell">暂无 ACL 规则</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnSaveACL').onclick = async () => {
      try {
        await window.apiFetch('/api/ext/admin/acl', {
          method: 'POST',
          body: {
            subject_type: document.getElementById('aclSubjectType').value,
            subject_id: document.getElementById('aclSubjectId').value.trim() || '*',
            path_prefix: document.getElementById('aclPath').value.trim() || '/',
            can_read: document.getElementById('aclRead').checked,
            can_download: document.getElementById('aclDownload').checked,
            can_upload: document.getElementById('aclUpload').checked,
            can_create: document.getElementById('aclCreate').checked,
            can_overwrite: document.getElementById('aclOverwrite').checked,
            can_rename: document.getElementById('aclRename').checked,
            can_delete: document.getElementById('aclDelete').checked
          }
        });
        window.showToast('ACL 规则已保存', 'success');
        renderACLTab(panel);
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    document.getElementById('btnSimACL').onclick = async () => {
      try {
        const res = await window.apiFetch('/api/ext/admin/acl/simulate', {
          method: 'POST',
          body: {
            path: document.getElementById('simPath').value.trim() || '/',
            client_ip: document.getElementById('simIP').value.trim()
          }
        });
        document.getElementById('simResult').textContent =
          `生效结果：角色=${res.effective_role} | 查=${res.permissions.can_read} 下=${res.permissions.can_download} 传=${res.permissions.can_upload} 建=${res.permissions.can_create} 覆=${res.permissions.can_overwrite} 改=${res.permissions.can_rename} 删=${res.permissions.can_delete} | 永久删除=${res.allow_permanent_delete}`;
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    panel.querySelectorAll('[data-del-acl]').forEach(btn => {
      btn.onclick = async () => {
        await window.apiFetch(`/api/ext/admin/acl/${btn.dataset.delAcl}`, { method: 'DELETE' });
        window.showToast('已删除规则', 'success');
        renderACLTab(panel);
      };
    });
  }

  // 2. IP 白名单管理
  async function renderWhitelistTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/ip-whitelist');
    const items = data.items || [];
    const myIP = currentBootstrap?.identity?.client_ip || '';
    panel.innerHTML = `
      <div class="card">
        <h4>添加免登录直删 IP 白名单（支持单 IP 或 CIDR，全局作用于游客可见目录）</h4>
        <p class="file-subpath">当前你的终端局域网 IP：<strong>${window.escapeHtml(myIP)}</strong> <button class="btn btn-outline btn-sm" id="btnFillMyIP">一键填入</button></p>
        <div class="form-grid">
          <div class="form-field"><label>IP 或 CIDR 网段</label><input id="wlCidr" placeholder="192.168.1.50 或 192.168.1.0/24" /></div>
          <div class="form-field"><label>备注说明</label><input id="wlLabel" placeholder="例如：行政办公机" /></div>
        </div>
        <div class="checkbox-group">
          <label><input type="checkbox" id="wlEnabled" checked /> 立即启用</label>
          <label><input type="checkbox" id="wlPermDelete" /> 允许跳过回收站永久物理删除（高危）</label>
        </div>
        <button class="btn btn-primary btn-sm" id="btnAddWL">保存白名单条目</button>
      </div>

      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>IP / CIDR</th><th>备注</th><th>状态</th><th>永久删除</th><th>操作</th></tr></thead>
          <tbody>
            ${items.map(it => `<tr>
              <td><code>${window.escapeHtml(it.cidr_or_ip)}</code></td>
              <td>${window.escapeHtml(it.label || '-')}</td>
              <td>${it.enabled ? '<span class="badge badge-trust">启用</span>' : '<span class="badge badge-warn">停用</span>'}</td>
              <td>${it.allow_permanent_delete ? '<span class="badge badge-danger">允许永久删除</span>' : '仅移入回收站'}</td>
              <td class="row-actions">
                <button class="icon-btn" data-toggle-wl="${it.id}" data-enabled="${it.enabled ? 0 : 1}">${it.enabled ? '停用' : '启用'}</button>
                <button class="icon-btn" data-toggle-perm="${it.id}" data-perm="${it.allow_permanent_delete ? 0 : 1}">${it.allow_permanent_delete ? '关闭永久删' : '开启永久删'}</button>
                <button class="icon-btn danger" data-del-wl="${it.id}">删除</button>
              </td>
            </tr>`).join('') || '<tr><td colspan="5" class="empty-cell">暂无 IP 白名单条目</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnFillMyIP').onclick = () => { document.getElementById('wlCidr').value = myIP; };
    document.getElementById('btnAddWL').onclick = async () => {
      try {
        await window.apiFetch('/api/ext/admin/ip-whitelist', {
          method: 'POST',
          body: {
            cidr_or_ip: document.getElementById('wlCidr').value.trim(),
            label: document.getElementById('wlLabel').value.trim(),
            enabled: document.getElementById('wlEnabled').checked,
            allow_permanent_delete: document.getElementById('wlPermDelete').checked
          }
        });
        window.showToast('白名单条目已保存', 'success');
        renderWhitelistTab(panel);
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    panel.querySelectorAll('[data-toggle-wl]').forEach(btn => {
      btn.onclick = async () => {
        const item = items.find(i => i.id === Number(btn.dataset.toggleWl));
        await window.apiFetch(`/api/ext/admin/ip-whitelist/${item.id}`, {
          method: 'PUT',
          body: { ...item, enabled: btn.dataset.enabled === '1' }
        });
        renderWhitelistTab(panel);
      };
    });

    panel.querySelectorAll('[data-toggle-perm]').forEach(btn => {
      btn.onclick = async () => {
        const item = items.find(i => i.id === Number(btn.dataset.togglePerm));
        await window.apiFetch(`/api/ext/admin/ip-whitelist/${item.id}`, {
          method: 'PUT',
          body: { ...item, allow_permanent_delete: btn.dataset.perm === '1' }
        });
        renderWhitelistTab(panel);
      };
    });

    panel.querySelectorAll('[data-del-wl]').forEach(btn => {
      btn.onclick = async () => {
        await window.apiFetch(`/api/ext/admin/ip-whitelist/${btn.dataset.delWl}`, { method: 'DELETE' });
        renderWhitelistTab(panel);
      };
    });
  }

  // 3. 回收站管理
  async function renderTrashTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/trash');
    const items = data.items || [];
    panel.innerHTML = `
      <div class="toolbar">
        <strong>回收站列表（共 ${items.length} 项）</strong>
        <button class="btn btn-danger btn-sm" id="btnEmptyTrash" ${items.length ? '' : 'disabled'}>🔥 一键清空回收站</button>
      </div>
      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>原路径</th><th>大小</th><th>删除人 / IP</th><th>删除时间</th><th>自动过期时间</th><th>操作</th></tr></thead>
          <tbody>
            ${items.map(it => `<tr>
              <td><code>${window.escapeHtml(it.original_path)}</code></td>
              <td>${it.is_dir ? '目录' : window.formatBytes(it.size_bytes)}</td>
              <td>${window.escapeHtml(it.deleted_by || it.deleted_role)} (${window.escapeHtml(it.client_ip)})</td>
              <td>${window.formatTime(it.deleted_at)}</td>
              <td>${window.formatTime(it.expire_at)}</td>
              <td class="row-actions">
                <button class="icon-btn" data-restore="${it.id}">↩️ 还原</button>
                <button class="icon-btn danger" data-purge="${it.id}">彻底删除</button>
              </td>
            </tr>`).join('') || '<tr><td colspan="6" class="empty-cell">回收站为空</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnEmptyTrash').onclick = async () => {
      if (!confirm('确认彻底清空回收站？清空后不可恢复！')) return;
      await window.apiFetch('/api/ext/admin/trash/empty', { method: 'POST' });
      window.showToast('回收站已清空', 'success');
      renderTrashTab(panel);
    };

    panel.querySelectorAll('[data-restore]').forEach(btn => {
      btn.onclick = async () => {
        try {
          await window.apiFetch(`/api/ext/admin/trash/${btn.dataset.restore}/restore`, { method: 'POST' });
          window.showToast('已还原文件', 'success');
          renderTrashTab(panel);
        } catch (e) { window.showToast(e.message, 'error'); }
      };
    });

    panel.querySelectorAll('[data-purge]').forEach(btn => {
      btn.onclick = async () => {
        if (!confirm('确认彻底删除该文件？')) return;
        await window.apiFetch(`/api/ext/admin/trash/${btn.dataset.purge}`, { method: 'DELETE' });
        window.showToast('已彻底删除', 'success');
        renderTrashTab(panel);
      };
    });
  }

  // 4. 审计日志
  async function renderAuditTab(panel, filters = {}) {
    const params = new URLSearchParams({ limit: '50', ...filters });
    const data = await window.apiFetch(`/api/ext/admin/audit-logs?${params.toString()}`);
    const logs = data.logs || [];
    panel.innerHTML = `
      <div class="card">
        <div class="form-grid">
          <div class="form-field"><label>动作类型</label><input id="auditAction" value="${window.escapeHtml(filters.action || '')}" placeholder="如 upload / delete_permanent" /></div>
          <div class="form-field"><label>客户端 IP</label><input id="auditIP" value="${window.escapeHtml(filters.ip || '')}" placeholder="192.168.1.50" /></div>
          <div class="form-field"><label>路径关键字</label><input id="auditPath" value="${window.escapeHtml(filters.path || '')}" placeholder="/dropzone" /></div>
        </div>
        <div class="toolbar-left">
          <button class="btn btn-primary btn-sm" id="btnFilterAudit">筛选查询</button>
          <a class="btn btn-outline btn-sm" href="/api/ext/admin/audit-logs/export.csv?${params.toString()}" download>📥 导出 CSV</a>
        </div>
      </div>
      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>时间</th><th>IP / 客户端</th><th>操作者</th><th>动作</th><th>目标路径</th><th>状态</th></tr></thead>
          <tbody>
            ${logs.map(l => `<tr>
              <td>${window.formatTime(l.created_at)}</td>
              <td>${window.escapeHtml(l.client_ip)} (${window.escapeHtml(l.client_type || 'web')})</td>
              <td>${window.escapeHtml(l.actor_name || l.actor_role)}</td>
              <td><code>${window.escapeHtml(l.action)}</code></td>
              <td><code>${window.escapeHtml(l.target_path)}</code></td>
              <td>${l.status === 'success' ? '<span class="badge badge-trust">成功</span>' : `<span class="badge badge-danger">${window.escapeHtml(l.status)}</span>`}</td>
            </tr>`).join('') || '<tr><td colspan="6" class="empty-cell">暂无审计记录</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnFilterAudit').onclick = () => {
      renderAuditTab(panel, {
        action: document.getElementById('auditAction').value.trim(),
        ip: document.getElementById('auditIP').value.trim(),
        path: document.getElementById('auditPath').value.trim()
      });
    };
  }

  // 5. 上传与配额策略
  async function renderPolicyTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/policies');
    const policies = data.policies || [];
    panel.innerHTML = `
      <div class="card">
        <h4>配置目录 / 全局配额与上传规则</h4>
        <div class="form-grid">
          <div class="form-field"><label>目录前缀（/ 表示全局）</label><input id="polPath" value="/" /></div>
          <div class="form-field"><label>容量配额（MB，0 为不限）</label><input id="polQuotaMB" type="number" value="0" /></div>
          <div class="form-field"><label>单文件上限（MB，0 为不限）</label><input id="polMaxFileMB" type="number" value="0" /></div>
          <div class="form-field"><label>扩展名模式</label>
            <select id="polExtMode"><option value="none">不限制</option><option value="blacklist">黑名单禁止</option><option value="whitelist">白名单允许</option></select>
          </div>
          <div class="form-field"><label>扩展名列表（逗号分隔，不含点）</label><input id="polExtList" placeholder="exe,bat,sh,msi" /></div>
        </div>
        <button class="btn btn-primary btn-sm" id="btnSavePolicy">保存策略</button>
      </div>
      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>目录前缀</th><th>容量配额</th><th>单文件上限</th><th>扩展名策略</th><th>操作</th></tr></thead>
          <tbody>
            ${policies.map(p => `<tr>
              <td><code>${window.escapeHtml(p.path_prefix)}</code></td>
              <td>${p.quota_bytes > 0 ? window.formatBytes(p.quota_bytes) : '不限'}</td>
              <td>${p.max_file_size_bytes > 0 ? window.formatBytes(p.max_file_size_bytes) : '不限'}</td>
              <td>${window.escapeHtml(p.ext_mode)} ${(p.ext_list || []).join(',')}</td>
              <td><button class="icon-btn danger" data-del-pol="${p.id}">删除</button></td>
            </tr>`).join('') || '<tr><td colspan="5" class="empty-cell">暂无策略</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnSavePolicy').onclick = async () => {
      const extList = document.getElementById('polExtList').value.split(',').map(s => s.trim().toLowerCase().replace(/^\./, '')).filter(Boolean);
      try {
        await window.apiFetch('/api/ext/admin/policies', {
          method: 'PUT',
          body: {
            path_prefix: document.getElementById('polPath').value.trim() || '/',
            quota_bytes: Math.max(0, Number(document.getElementById('polQuotaMB').value || 0)) * 1024 * 1024,
            max_file_size_bytes: Math.max(0, Number(document.getElementById('polMaxFileMB').value || 0)) * 1024 * 1024,
            ext_mode: document.getElementById('polExtMode').value,
            ext_list: extList
          }
        });
        window.showToast('策略已保存', 'success');
        renderPolicyTab(panel);
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    panel.querySelectorAll('[data-del-pol]').forEach(btn => {
      btn.onclick = async () => {
        await window.apiFetch(`/api/ext/admin/policies/${btn.dataset.delPol}`, { method: 'DELETE' });
        renderPolicyTab(panel);
      };
    });
  }

  // 6. Android 版本发布
  async function renderReleasesTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/app-releases');
    const list = data.releases || [];
    panel.innerHTML = `
      <div class="card">
        <h4>发布新版本 Android 客户端（纯局域网自托管升级）</h4>
        <div class="form-grid">
          <div class="form-field"><label>Version Code（递增整数，如 10002）</label><input id="relCode" type="number" placeholder="10002" /></div>
          <div class="form-field"><label>Version Name（如 1.0.1）</label><input id="relName" placeholder="1.0.1" /></div>
          <div class="form-field"><label>选择签名 APK 文件</label><input id="relApk" type="file" accept=".apk" /></div>
        </div>
        <div class="form-field"><label>更新日志</label><textarea id="relNotes" rows="3" placeholder="1. 修复已知问题&#10;2. 优化大文件上传体验"></textarea></div>
        <div class="checkbox-group">
          <label><input type="checkbox" id="relForce" /> 强制升级（低于此版本禁止跳过更新）</label>
          <label><input type="checkbox" id="relEnabled" checked /> 立即启用发布</label>
        </div>
        <button class="btn btn-primary btn-sm" id="btnPublishApk">上传并发布 APK</button>
      </div>
      <div class="table-wrap">
        <table class="file-table">
          <thead><tr><th>版本</th><th>文件名 / 大小</th><th>SHA-256</th><th>状态</th><th>更新日志</th><th>操作</th></tr></thead>
          <tbody>
            ${list.map(r => `<tr>
              <td><strong>v${window.escapeHtml(r.version_name)}</strong><div class="file-subpath">code: ${r.version_code}</div></td>
              <td>${window.escapeHtml(r.apk_file_name)}<div class="file-subpath">${window.formatBytes(r.file_size_bytes)}</div></td>
              <td><code style="font-size:11px;">${window.escapeHtml((r.sha256 || '').slice(0, 16))}...</code></td>
              <td>
                ${r.enabled ? '<span class="badge badge-trust">已启用</span>' : '<span class="badge badge-warn">已下架</span>'}
                ${r.force_update ? '<span class="badge badge-danger">强制</span>' : ''}
              </td>
              <td style="max-width:220px;white-space:pre-wrap;font-size:12px;">${window.escapeHtml(r.release_notes || '')}</td>
              <td class="row-actions">
                <a class="icon-btn" href="/api/ext/app/android/download/${r.id}" download>⬇️</a>
                <button class="icon-btn danger" data-del-rel="${r.id}">删除</button>
              </td>
            </tr>`).join('') || '<tr><td colspan="6" class="empty-cell">暂未发布 Android 客户端版本</td></tr>'}
          </tbody>
        </table>
      </div>`;

    document.getElementById('btnPublishApk').onclick = async () => {
      const apk = document.getElementById('relApk').files?.[0];
      if (!apk) return window.showToast('请选择 .apk 文件', 'error');
      const fd = new FormData();
      fd.append('version_code', document.getElementById('relCode').value.trim());
      fd.append('version_name', document.getElementById('relName').value.trim());
      fd.append('release_notes', document.getElementById('relNotes').value);
      fd.append('force_update', document.getElementById('relForce').checked ? 'true' : 'false');
      fd.append('enabled', document.getElementById('relEnabled').checked ? 'true' : 'false');
      fd.append('apk', apk);
      try {
        await window.apiFetch('/api/ext/admin/app-releases', { method: 'POST', body: fd });
        window.showToast('Android 版本已发布', 'success');
        renderReleasesTab(panel);
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    panel.querySelectorAll('[data-del-rel]').forEach(btn => {
      btn.onclick = async () => {
        if (!confirm('确认删除该历史版本 APK？')) return;
        await window.apiFetch(`/api/ext/admin/app-releases/${btn.dataset.delRel}`, { method: 'DELETE' });
        renderReleasesTab(panel);
      };
    });
  }

  // 7. 系统设置与维护
  async function renderSettingsTab(panel) {
    const data = await window.apiFetch('/api/ext/admin/settings');
    const s = data.settings || {};
    panel.innerHTML = `
      <div class="card">
        <h4>系统基础设置与全局开关</h4>
        <div class="form-grid">
          <div class="form-field"><label>站点标题</label><input id="setSiteTitle" value="${window.escapeHtml(s.site_title || '局域网文件共享系统')}" /></div>
          <div class="form-field"><label>Logo 图片地址（可选）</label><input id="setLogoUrl" value="${window.escapeHtml(s.site_logo_url || '')}" placeholder="/custom/logo.png 或 data:image/..." /></div>
          <div class="form-field"><label>回收站保留天数</label><input id="setTrashDays" type="number" min="1" value="${Number(s.trash_retention_days || 30)}" /></div>
        </div>
        <div class="checkbox-group">
          <label><input type="checkbox" id="setGlobalDupCheck" ${s.global_dup_filename_check_enabled ? 'checked' : ''} /> <strong>开启文件名全局检查提醒</strong>（上传/重命名时检查全仓库是否存在同名文件并弱提醒）</label>
        </div>
        <button class="btn btn-primary btn-sm" id="btnSaveSettings">保存系统设置</button>
      </div>

      <div class="card">
        <h4>运维与数据维护工具</h4>
        <div class="toolbar-left">
          <button class="btn btn-secondary btn-sm" id="btnRebuildDup">🔍 立即重建全局文件名索引</button>
          <button class="btn btn-secondary btn-sm" id="btnRecalcQuota">📊 立即重算目录容量配额</button>
          <button class="btn btn-secondary btn-sm" id="btnCleanupMeta">🧹 清理 SMB 变动遗留的失效元数据</button>
        </div>
      </div>`;

    document.getElementById('btnSaveSettings').onclick = async () => {
      try {
        await window.apiFetch('/api/ext/admin/settings', {
          method: 'PUT',
          body: {
            site_title: document.getElementById('setSiteTitle').value.trim(),
            site_logo_url: document.getElementById('setLogoUrl').value.trim(),
            trash_retention_days: Number(document.getElementById('setTrashDays').value || 30),
            global_dup_filename_check_enabled: document.getElementById('setGlobalDupCheck').checked
          }
        });
        window.showToast('系统设置已保存', 'success');
      } catch (e) { window.showToast(e.message, 'error'); }
    };

    document.getElementById('btnRebuildDup').onclick = async () => {
      const r = await window.apiFetch('/api/ext/admin/maintenance/rebuild-dup-index', { method: 'POST' });
      window.showToast(`全局文件名索引重建完成，共索引 ${r.indexed_files} 个文件`, 'success');
    };
    document.getElementById('btnRecalcQuota').onclick = async () => {
      await window.apiFetch('/api/ext/admin/maintenance/recalc-quota', { method: 'POST' });
      window.showToast('配额缓存已刷新重算', 'success');
    };
    document.getElementById('btnCleanupMeta').onclick = async () => {
      const r = await window.apiFetch('/api/ext/admin/maintenance/cleanup-meta', { method: 'POST' });
      window.showToast(`已清理 ${r.removed_count} 条失效元数据`, 'success');
    };
  }

  return { open };
})();
