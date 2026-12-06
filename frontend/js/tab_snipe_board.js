// Tab 3: Bảng Giám Sát Sàn Ký Gửi & Lịch Sử Húp Hàng Real-Time
window.MX = window.MX || {};

window.MX.SnipeBoardTab = (function () {
  function fmtMoney(v) {
    const n = Number(v || 0);
    if (n >= 1000000000) return `${(n / 1000000000).toFixed(2)} tỷ`;
    if (n >= 1000000) return `${(n / 1000000).toFixed(2)} tr`;
    if (n >= 1000) return `${Math.round(n / 1000)}k`;
    return String(n);
  }

  function fmtTime(ms) {
    if (!ms) return '—';
    const d = new Date(ms);
    const pad = (x) => String(x).padStart(2, '0');
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())} ${pad(d.getDate())}/${pad(d.getMonth() + 1)}`;
  }

  function render() {
    const root = document.getElementById('tab-loot');
    if (!root) return;
    const sel = typeof window.getSelection === 'function' ? window.getSelection() : null;
    if (sel && !sel.isCollapsed && root.contains(sel.anchorNode)) return;

    const st = window.MX.state;
    const rows = st.rows || [];
    const rep = st.snipe_report || {};
    const hist = st.snipe_history || [];
    const esc = window.MX.esc;
    const priv = window.MX.privacy;

    const onlineRows = rows.filter((r) => r.runtime && r.runtime.running);
    const topItems = Array.isArray(rep.top_items) ? rep.top_items : [];

    root.innerHTML = `
      <div class="kpi-strip" style="margin-bottom:12px;">
        <div class="kpi-card">
          <div class="kpi-label">Tổng Đơn Đã Húp</div>
          <div class="kpi-val text-gold">${rep.total_orders || 0}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Tổng Số Lượng Món</div>
          <div class="kpi-val text-green">${rep.total_qty || 0}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Tổng Vàng Đã Chi</div>
          <div class="kpi-val text-gold">${fmtMoney(rep.total_gold || 0)}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Tổng Ngọc Đã Chi</div>
          <div class="kpi-val text-sky">${Number(rep.total_gem || 0).toLocaleString('vi-VN')}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Acc Đang Canh Sàn</div>
          <div class="kpi-val text-emerald">${onlineRows.length}</div>
        </div>
      </div>

      <div style="display:grid;grid-template-columns:1.15fr 0.85fr;gap:12px;margin-bottom:12px;">
        <div class="card" style="margin:0;">
          <div class="card-title"><span>⚡ Dàn Acc Đang Trực Sàn (Tab Canh &amp; Tốc Độ Phản Hồi)</span></div>
          <div class="table-wrap" style="max-height:230px;">
            <table class="data-table">
              <thead>
                <tr>
                  <th>Tài khoản</th>
                  <th>Server</th>
                  <th>Tab · Pha</th>
                  <th>Quét (Ping)</th>
                  <th>Đã húp</th>
                  <th>Trạng thái</th>
                </tr>
              </thead>
              <tbody>
                ${onlineRows.length === 0
                  ? `<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-dim);">Chưa có tab nào đang mở.</td></tr>`
                  : onlineRows.map((r) => {
                      const a = r.account || {};
                      const rt = r.runtime || {};
                      const dispUser = priv.maskUser(a.username, a.id);
                      const tabPha = `Tab ${rt.snipe_assigned_tabs || '1..4'}${rt.snipe_stagger_ms > 0 ? ` (+${rt.snipe_stagger_ms}ms)` : ''}`;
                      return `
                        <tr>
                          <td><b>${esc(dispUser)}</b></td>
                          <td>${esc(r.server_name || a.server_id)}</td>
                          <td><span class="badge b-tag">${esc(tabPha)}</span></td>
                          <td><b>${Number(rt.snipe_scan_count || 0).toLocaleString('vi-VN')}</b> <span class="text-dim">(${rt.snipe_last_scan_ms || 0}ms)</span></td>
                          <td class="text-gold"><b>${rt.snipe_bought_count || 0}</b></td>
                          <td><span class="small-sub">${esc(priv.maskText(rt.status_text || rt.fsm_state || '—'))}</span></td>
                        </tr>
                      `;
                    }).join('')}
              </tbody>
            </table>
          </div>
        </div>

        <div class="card" style="margin:0;">
          <div class="card-title"><span>📊 Top Vật Phẩm Húp Nhiều Nhất</span></div>
          <div class="table-wrap" style="max-height:230px;">
            <table class="data-table">
              <thead>
                <tr><th>Vật phẩm</th><th>Đơn</th><th>Tổng SL</th><th>Đã chi</th></tr>
              </thead>
              <tbody>
                ${topItems.length === 0
                  ? `<tr><td colspan="4" style="text-align:center;padding:18px;color:var(--text-dim);">Chưa có giao dịch nào.</td></tr>`
                  : topItems.slice(0, 15).map((it) => `
                    <tr>
                      <td><b>[${it.template_id}] ${esc(it.item_name)}</b></td>
                      <td class="text-green"><b>${it.count}</b></td>
                      <td>${it.total_qty}</td>
                      <td>${it.spent_gold > 0 ? `<span class="text-gold">${fmtMoney(it.spent_gold)} V</span>` : ''}${it.spent_gold > 0 && it.spent_gem > 0 ? ' · ' : ''}${it.spent_gem > 0 ? `<span class="text-sky">${it.spent_gem} N</span>` : ''}</td>
                    </tr>
                  `).join('')}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-title">
          <span>🏆 Nhật Ký Lịch Sử Húp Hàng Chi Tiết (${hist.length} đơn)</span>
          <button class="btn btn-xs btn-danger-ghost" id="btn-clear-snipe-hist">🗑 Xóa Lịch Sử</button>
        </div>
        <div class="table-wrap" style="max-height:340px;">
          <table class="data-table">
            <thead>
              <tr>
                <th>Thời gian</th>
                <th>Acc · Server</th>
                <th>Vật phẩm</th>
                <th>SL</th>
                <th>Đơn giá / Tổng giá</th>
                <th>Kèo &amp; Options</th>
              </tr>
            </thead>
            <tbody>
              ${hist.length === 0
                ? `<tr><td colspan="6" style="text-align:center;padding:24px;color:var(--text-dim);">Chưa húp món nào — khi acc KS trúng hàng trên Ký Gửi sẽ hiện ngay tại đây và bắn Telegram!</td></tr>`
                : hist.slice(0, 200).map((h) => {
                    const dispUser = priv.maskUser(h.username, h.account_id);
                    const isGem = h.currency === 'gem';
                    const curLbl = isGem ? 'Ngọc' : 'Vàng';
                    const curCls = isGem ? 'text-sky' : 'text-gold';
                    return `
                      <tr>
                        <td class="text-dim" style="white-space:nowrap;">${esc(fmtTime(h.bought_at))}</td>
                        <td><b>${esc(dispUser)}</b><span class="small-sub">${esc(h.server_name || '')}</span></td>
                        <td><b class="text-green">[${h.template_id}] ${esc(h.item_name || ('Item #' + h.template_id))}</b><span class="small-sub">Slot #${h.item_id || 0}</span></td>
                        <td><b>x${h.quantity || 1}</b></td>
                        <td class="${curCls}"><b>${fmtMoney(h.total_price)} ${curLbl}</b><span class="small-sub">Đơn giá: ${fmtMoney(h.unit_price)}</span></td>
                        <td><span>${esc(h.rule_name || '—')}</span>${h.options ? `<span class="small-sub text-dim">${esc(h.options)}</span>` : ''}</td>
                      </tr>
                    `;
                  }).join('')}
            </tbody>
          </table>
        </div>
      </div>
    `;

    const clearBtn = document.getElementById('btn-clear-snipe-hist');
    if (clearBtn) {
      clearBtn.onclick = async () => {
        if (!confirm('Xóa sạch toàn bộ lịch sử húp hàng Ký Gửi?')) return;
        try {
          await window.MX.api.ClearSnipeHistory();
          window.MX.toast('Đã xóa lịch sử húp hàng.', 'ok');
          await window.MX.refreshBootstrap();
        } catch (err) {
          window.MX.toast(String(err), 'err');
        }
      };
    }
  }

  return { render };
})();
