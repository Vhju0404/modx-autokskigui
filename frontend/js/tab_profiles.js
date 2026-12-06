// Tab 2: Cài Đặt Kèo Săn Ký Gửi — Giao diện dễ hiểu, gọn mắt cho người chơi NRO
window.MX = window.MX || {};

window.MX.ProfilesTab = (function () {
  let activeId = '';

  function intInput(id, def) {
    const el = document.getElementById(id);
    if (!el) return def;
    const n = parseInt(el.value, 10);
    return Number.isNaN(n) ? def : n;
  }

  function summarizeProfile(p) {
    const rules = Array.isArray(p.snipe_rules) ? p.snipe_rules.filter((r) => r.enabled).length : 0;
    const delay = p.snipe_scan_delay_ms || 120;
    const afk = p.snipe_anti_afk_mode === 'jump' ? 'Nhảy KOK' : (p.snipe_anti_afk_mode === 'off' ? 'Tắt AFK' : 'Nhích 1px');
    const tags = [`${rules} món săn`, `${delay}ms`, afk];
    if (p.headless_mode) tags.push('👻 Treo ngầm');
    return tags.join(' · ');
  }

  function ruleRowHtml(r) {
    const esc = window.MX.esc;
    return `
      <tr class="rule-row" data-rid="${esc(r.id || '')}">
        <td style="text-align:center;"><input type="checkbox" class="r-on" ${r.enabled !== false ? 'checked' : ''} /></td>
        <td><input type="text" class="r-name" value="${esc(r.name || '')}" placeholder="Vd: Khúc mía rẻ" style="width:100%;min-width:130px;" /></td>
        <td><input type="text" class="r-ids" value="${esc(r.item_ids || '')}" placeholder="750;65;1612" style="width:100%;min-width:120px;font-family:Consolas,monospace;" /></td>
        <td>
          <select class="r-cur" style="width:105px;">
            <option value="gold" ${(r.currency || 'gold') === 'gold' ? 'selected' : ''}>Vàng</option>
            <option value="gem" ${r.currency === 'gem' ? 'selected' : ''}>Ngọc</option>
            <option value="any" ${r.currency === 'any' ? 'selected' : ''}>Vàng / Ngọc</option>
          </select>
        </td>
        <td>
          <select class="r-pmode" style="width:115px;">
            <option value="unit" ${(r.price_mode || 'unit') === 'unit' ? 'selected' : ''}>Giá mỗi cái</option>
            <option value="total" ${r.price_mode === 'total' ? 'selected' : ''}>Tổng cả cục</option>
          </select>
        </td>
        <td><input type="number" class="r-price" value="${Number(r.max_price || 0)}" min="1" style="width:115px;" /></td>
        <td>
          <div style="display:flex;gap:4px;align-items:center;">
            <input type="number" class="r-minq" value="${Number(r.min_qty || 1)}" min="1" style="width:52px;" title="Số lượng ít nhất" />
            <span class="text-dim">–</span>
            <input type="number" class="r-maxq" value="${Number(r.max_qty || 0)}" min="0" style="width:56px;" title="Số lượng tối đa (0 = mua mọi số lượng)" />
          </div>
        </td>
        <td><input type="text" class="r-opts" value="${esc(r.options || '')}" placeholder="Bỏ trống hoặc 107:3" style="width:100%;min-width:125px;font-family:Consolas,monospace;" title="Lọc theo chỉ số/sao (vd 107:3 là tối thiểu 3 sao pha lê). Bỏ trống nếu không cần lọc." /></td>
        <td style="text-align:center;"><button type="button" class="btn btn-xs btn-danger-ghost r-del" title="Xóa dòng này">✕</button></td>
      </tr>
    `;
  }

  function render() {
    const root = document.getElementById('tab-profiles');
    const st = window.MX.state;
    const profiles = st.profiles || [];
    if (!activeId || !profiles.some((p) => p.id === activeId)) {
      activeId = profiles[0]?.id || '';
    }
    const cur = profiles.find((p) => p.id === activeId);
    const esc = window.MX.esc;

    root.innerHTML = `
      <div class="split-layout">
        <div class="split-left">
          <div style="display:flex;gap:6px;">
            <button class="btn btn-primary btn-sm" style="flex:1;" id="btn-prof-new">＋ Tạo Bộ Kèo</button>
            <button class="btn btn-secondary btn-sm" id="btn-prof-dup" title="Nhân bản bộ kèo đang chọn">❐</button>
          </div>
          <div id="prof-list" style="display:flex;flex-direction:column;gap:6px;">
            ${profiles.map((p) => `
              <div class="profile-card ${p.id === activeId ? 'active' : ''}" data-pid="${esc(p.id)}">
                <div class="profile-card-name">${esc(p.name)}</div>
                <div class="profile-card-mode">${esc(summarizeProfile(p))}</div>
              </div>
            `).join('')}
          </div>
        </div>
        <div class="split-right" id="prof-editor">
          ${cur ? renderEditor(cur) : '<div class="card text-dim">Bấm <b>＋ Tạo Bộ Kèo</b> để bắt đầu.</div>'}
        </div>
      </div>
    `;

    root.querySelectorAll('.profile-card').forEach((el) => {
      el.onclick = () => {
        activeId = el.dataset.pid;
        render();
      };
    });

    document.getElementById('btn-prof-new').onclick = async () => {
      const base = cur
        ? { ...cur, id: '', name: 'Bộ Kèo KS Mới' }
        : {
            id: '',
            name: 'Bộ Kèo KS Mới',
            description: 'Săn đồ rẻ trên Ký Gửi',
            snipe_enabled: true,
            snipe_map_id: 84,
            snipe_npc_id: -1,
            snipe_npc_name: 'ký gửi;kí gửi;king furry;santa',
            snipe_menu_keyword: 'ký gửi;kí gửi;mua bán',
            snipe_menu_index: -1,
            snipe_scan_mode: 'fast_packet',
            snipe_tabs: [0, 1, 2, 3],
            snipe_page_mode: 'first',
            snipe_scan_delay_ms: 100,
            snipe_post_buy_sec: 10,
            snipe_skip_own_item: true,
            snipe_multi_mode: 'stagger',
            snipe_anti_afk_mode: 'nudge',
            snipe_auto_skill: false,
            snipe_skill_mode: 'ids',
            snipe_skill_ids: '24;0',
            snipe_rules: [],
            game_speed: 1.0,
            char_speed: 9,
            target_fps: 20,
            show_char_graphics: true,
            horizontal_inventory: true,
          };
      try {
        const saved = await window.MX.api.SaveProfile(base);
        activeId = saved.id;
        window.MX.toast('Đã tạo bộ Kèo mới!', 'ok');
        await window.MX.refreshBootstrap();
      } catch (err) { window.MX.toast(String(err), 'err'); }
    };

    document.getElementById('btn-prof-dup').onclick = async () => {
      if (!cur) return;
      try {
        const saved = await window.MX.api.SaveProfile({ ...cur, id: '', name: `${cur.name} (Copy)` });
        activeId = saved.id;
        window.MX.toast('Đã nhân bản bộ Kèo!', 'ok');
        await window.MX.refreshBootstrap();
      } catch (err) { window.MX.toast(String(err), 'err'); }
    };

    if (cur) bindEditorEvents(cur);
  }

  function renderEditor(p) {
    const esc = window.MX.esc;
    const tabs = Array.isArray(p.snipe_tabs) && p.snipe_tabs.length ? p.snipe_tabs : [0, 1, 2, 3];
    const rules = Array.isArray(p.snipe_rules) ? p.snipe_rules : [];
    const afkMode = p.snipe_anti_afk_mode || 'nudge';
    return `
      <div class="card">
        <div class="card-title">
          <span>📋 Thông Tin Bộ Kèo</span>
          <div style="display:flex;gap:8px;">
            <button class="btn btn-danger-ghost btn-sm" id="btn-prof-del">🗑 Xóa</button>
            <button class="btn btn-primary btn-sm" id="btn-prof-save">💾 Lưu &amp; Áp Dụng Ngay</button>
          </div>
        </div>
        <div class="form-grid-2">
          <div class="field"><label>Tên Bộ Kèo</label><input type="text" id="p-name" value="${esc(p.name)}" /></div>
          <div class="field"><label>Ghi chú ngắn</label><input type="text" id="p-desc" value="${esc(p.description || '')}" /></div>
        </div>
        <label class="check-row" style="margin-top:10px;">
          <input type="checkbox" id="p-snipe-on" ${p.snipe_enabled !== false ? 'checked' : ''} />
          <b>⚡ Bật tự động KS Ký Gửi (thấy đúng món rẻ là mua ngay lập tức)</b>
        </label>
      </div>

      <div class="card">
        <div class="card-title">
          <span>🎯 Danh Sách Đồ Cần Săn (Mỗi Dòng 1 Giá Riêng)</span>
          <div style="display:flex;gap:6px;flex-wrap:wrap;">
            <button type="button" class="btn btn-secondary btn-xs" id="btn-rule-preset-star">＋ Mẫu Đồ 3 Sao</button>
            <button type="button" class="btn btn-sky btn-xs" id="btn-rule-add">＋ Thêm Món Cần Săn</button>
          </div>
        </div>
        <div class="table-wrap" style="max-height:260px;">
          <table class="data-table">
            <thead>
              <tr>
                <th style="width:36px;">Bật</th>
                <th>Tên món (tự đặt)</th>
                <th>ID Vật Phẩm (cách ;)</th>
                <th>Mua bằng</th>
                <th>Tính giá theo</th>
                <th>Mua khi giá &lt;=</th>
                <th>Số lượng (Từ–Đến)</th>
                <th>Chỉ số / Sao (tùy chọn)</th>
                <th style="width:42px;">Xóa</th>
              </tr>
            </thead>
            <tbody id="rules-tbody">
              ${rules.length > 0 ? rules.map(ruleRowHtml).join('') : `<tr class="rule-empty"><td colspan="9" style="text-align:center;padding:18px;color:var(--text-dim);">Chưa có món nào — bấm <b>＋ Thêm Món Cần Săn</b> để thêm nhé!</td></tr>`}
            </tbody>
          </table>
        </div>
        <div class="small-sub" style="margin-top:8px;">
          💡 <b>Ví dụ dễ hiểu:</b> Săn Khúc mía &amp; Đậu 7 giá dưới 500k/cái → ô ID nhập <code>750;65;1612</code>, chọn <b>Vàng</b> · <b>Giá mỗi cái</b> · Giá &lt;= <code>500000</code> · SL <code>1 – 99</code> (nhập <code>0</code> ở ô Đến là mua mọi số lượng). Cần lọc đồ 3 sao thì ô Chỉ số nhập <code>107:3</code>.
        </div>
      </div>

      <div class="card">
        <div class="card-title">⚡ Tốc Độ Quét &amp; Chống Mất Kết Nối (24/7)</div>
        <div class="form-grid-3">
          <div class="field">
            <label>Tốc độ quét lại shop (ms — càng nhỏ càng nhanh)</label>
            <input type="number" id="p-delay" value="${p.snipe_scan_delay_ms || 100}" min="50" max="10000" />
          </div>
          <div class="field">
            <label>Nghỉ sau khi mua được đồ (giây · 0 = mua tiếp ngay)</label>
            <input type="number" id="p-postbuy" value="${p.snipe_post_buy_sec ?? 10}" min="0" max="600" />
          </div>
          <div class="field">
            <label>Đồ mới đăng thường nằm ở đâu?</label>
            <select id="p-pagemode">
              <option value="first" ${(p.snipe_page_mode || 'first') === 'first' ? 'selected' : ''}>Trang đầu (Trang 1)</option>
              <option value="last" ${p.snipe_page_mode === 'last' ? 'selected' : ''}>Trang cuối</option>
              <option value="both" ${p.snipe_page_mode === 'both' ? 'selected' : ''}>Quét cả Trang đầu &amp; Cuối</option>
            </select>
          </div>
          <div class="field">
            <label>Chọn các Tab Ký Gửi cần canh</label>
            <div style="display:flex;gap:12px;align-items:center;height:32px;flex-wrap:wrap;">
              ${[0, 1, 2, 3].map((t) => `<label class="check-row" style="margin:0;"><input type="checkbox" class="chk-snipetab" value="${t}" ${tabs.includes(t) ? 'checked' : ''} /> Tab ${t + 1}</label>`).join('')}
            </div>
          </div>
          <div class="field">
            <label>Khi chạy nhiều acc cùng Server</label>
            <select id="p-multimode">
              <option value="stagger" ${(p.snipe_multi_mode || 'stagger') === 'stagger' ? 'selected' : ''}>Chia nhịp luân phiên (nhanh hơn, đỡ spam)</option>
              <option value="split_tabs" ${p.snipe_multi_mode === 'split_tabs' ? 'selected' : ''}>Mỗi acc canh riêng từng Tab</option>
              <option value="independent" ${p.snipe_multi_mode === 'independent' ? 'selected' : ''}>Mạnh ai nấy quét hết</option>
            </select>
          </div>
          <div class="field">
            <label>Chống mất kết nối (đứng lâu không bị kick AFK)</label>
            <select id="p-antiafk">
              <option value="nudge" ${afkMode === 'nudge' ? 'selected' : ''}>🚶 Nhích 1 bước nhỏ mỗi 10s (êm, khuyên dùng)</option>
              <option value="jump" ${afkMode === 'jump' ? 'selected' : ''}>🦘 Nhảy nhảy tại chỗ (như Up Đệ Kaioken)</option>
              <option value="off" ${afkMode === 'off' ? 'selected' : ''}>Tắt</option>
            </select>
          </div>
        </div>
        <div class="check-grid" style="margin-top:10px;">
          <label class="check-row"><input type="checkbox" id="p-skipown" ${p.snipe_skip_own_item !== false ? 'checked' : ''} /> 🛡️ Tự né đồ của chính acc mình đăng bán</label>
        </div>

        <details class="adv-details">
          <summary>⚙️ Cài đặt nâng cao cho Server Lậu (đổi Map / NPC / Cách mở shop — bấm để mở ▾)</summary>
          <div class="form-grid-3">
            <div class="field">
              <label>Map đứng Ký Gửi (NRO gốc = 84 Siêu Thị)</label>
              <input type="number" id="p-map" value="${p.snipe_map_id ?? 84}" min="0" />
            </div>
            <div class="field">
              <label>Kiểu làm mới cửa hàng</label>
              <select id="p-scanmode">
                <option value="fast_packet" ${(p.snipe_scan_mode || 'fast_packet') === 'fast_packet' ? 'selected' : ''}>Siêu tốc (tự mở lại NPC nếu SV chặn)</option>
                <option value="reopen_npc" ${p.snipe_scan_mode === 'reopen_npc' ? 'selected' : ''}>Luôn bấm mở lại NPC mỗi nhịp</option>
              </select>
            </div>
            <div class="field">
              <label>Khu đứng canh</label>
              <div style="display:flex;gap:6px;">
                <select id="p-zstrat" style="flex:1;">
                  <option value="stay" ${(p.zone_strategy || 'stay') === 'stay' ? 'selected' : ''}>Giữ khu hiện tại</option>
                  <option value="fixed" ${p.zone_strategy === 'fixed' ? 'selected' : ''}>Vào khu cố định</option>
                </select>
                <input type="number" id="p-zfixed" value="${p.fixed_zone_id || 0}" min="0" style="width:72px;" title="Số khu" />
              </div>
            </div>
            <div class="field">
              <label>Tên NPC Ký Gửi (cách nhau dấu ;)</label>
              <input type="text" id="p-npcname" value="${esc(p.snipe_npc_name || 'ký gửi;kí gửi;king furry;santa')}" />
            </div>
            <div class="field">
              <label>Chữ trên dòng Menu mở Ký Gửi</label>
              <input type="text" id="p-menukw" value="${esc(p.snipe_menu_keyword || 'ký gửi;kí gửi;mua bán')}" />
            </div>
            <div class="field">
              <label>ID NPC / Số thứ tự dòng Menu (-1 = tự tìm)</label>
              <div style="display:flex;gap:6px;">
                <input type="number" id="p-npcid" value="${p.snipe_npc_id ?? -1}" min="-1" style="width:50%;" title="ID NPC (-1 = tự dò theo tên)" />
                <input type="number" id="p-menuidx" value="${p.snipe_menu_index ?? -1}" min="-1" max="10" style="width:50%;" title="Dòng menu (-1 = tự tìm theo chữ)" />
              </div>
            </div>
          </div>
        </details>
      </div>

      <div class="card">
        <div class="card-title">🛠️ Auto Skill, Tốc Độ Game &amp; Tối Ưu VPS</div>
        <div class="form-grid-3" style="margin-bottom:8px;">
          <div class="field">
            <label>Auto Skill (bật khiên / chiêu phụ)</label>
            <select id="p-skmode">
              <option value="ids" ${(p.snipe_skill_mode || 'ids') === 'ids' ? 'selected' : ''}>Dùng theo ID Skill bên cạnh</option>
              <option value="all" ${p.snipe_skill_mode === 'all' ? 'selected' : ''}>Dùng tất cả Skill</option>
            </select>
          </div>
          <div class="field">
            <label>ID Skill (cách nhau ; — vd 24;0 hoặc 19)</label>
            <input type="text" id="p-skids" value="${esc(p.snipe_skill_ids || '24;0')}" placeholder="24;0" />
          </div>
          <div class="field">
            <label>Ăn đậu khi HP / MP dưới (%)</label>
            <div style="display:flex;gap:6px;">
              <input type="number" id="p-beanhp" value="${p.auto_bean_hp ?? 25}" min="0" max="95" style="width:50%;" title="HP %" />
              <input type="number" id="p-beanmp" value="${p.auto_bean_mp ?? 20}" min="0" max="95" style="width:50%;" title="MP %" />
            </div>
          </div>
          <div class="field"><label>Tốc độ game (Cheat 1 – 5)</label><input type="number" step="0.5" id="p-gspeed" value="${p.game_speed || 1}" min="1" max="5" /></div>
          <div class="field"><label>Tốc độ chạy nhân vật</label><input type="number" id="p-cspeed" value="${p.char_speed || 9}" min="4" max="15" /></div>
          <div class="field"><label>FPS khi thu nhỏ (nhẹ CPU)</label><input type="number" id="p-fps" value="${p.target_fps || 20}" min="8" max="60" /></div>
        </div>
        <div class="check-grid">
          <label class="check-row"><input type="checkbox" id="p-autoskill" ${p.snipe_auto_skill ? 'checked' : ''} /> ⚔️ Bật Auto Skill</label>
          <label class="check-row"><input type="checkbox" id="p-showchar" ${p.show_char_graphics !== false ? 'checked' : ''} /> 🧍 Hiện nhân vật &amp; NPC</label>
          <label class="check-row"><input type="checkbox" id="p-horizinv" ${p.horizontal_inventory !== false ? 'checked' : ''} /> 🎒 Hành trang ngang 5 cột</label>
          <label class="check-row"><input type="checkbox" id="p-black" ${p.black_screen_vps ? 'checked' : ''} /> 🌑 Màn đen siêu nhẹ VPS</label>
          <label class="check-row"><input type="checkbox" id="p-headless" ${p.headless_mode ? 'checked' : ''} /> 👻 <b>Treo ngầm không cửa sổ (Headless VPS)</b></label>
        </div>
      </div>
    `;
  }

  function appendRuleRow(tb, ruleObj) {
    const empty = tb.querySelector('.rule-empty');
    if (empty) empty.remove();
    const tmp = document.createElement('tbody');
    tmp.innerHTML = ruleRowHtml(ruleObj).trim();
    const tr = tmp.firstElementChild;
    tr.querySelector('.r-del').onclick = () => tr.remove();
    tb.appendChild(tr);
  }

  function bindEditorEvents(cur) {
    const tb = document.getElementById('rules-tbody');
    if (tb) {
      tb.querySelectorAll('.r-del').forEach((b) => {
        b.onclick = () => b.closest('tr').remove();
      });
    }

    document.getElementById('btn-rule-add').onclick = () => {
      appendRuleRow(tb, {
        id: '',
        enabled: true,
        name: 'Món săn mới',
        item_ids: '',
        currency: 'gold',
        price_mode: 'unit',
        max_price: 500000,
        min_qty: 1,
        max_qty: 99,
        options: '',
      });
    };

    document.getElementById('btn-rule-preset-star').onclick = () => {
      appendRuleRow(tb, {
        id: '',
        enabled: true,
        name: 'Đồ 3 sao giá rẻ',
        item_ids: '',
        currency: 'gold',
        price_mode: 'total',
        max_price: 30000000,
        min_qty: 1,
        max_qty: 1,
        options: '107:3',
      });
    };

    document.getElementById('btn-prof-save').onclick = async () => {
      try {
        const snipeTabs = Array.from(document.querySelectorAll('.chk-snipetab:checked')).map((el) => parseInt(el.value, 10));
        const rules = Array.from(document.querySelectorAll('#rules-tbody tr.rule-row')).map((tr) => ({
          id: tr.dataset.rid || '',
          enabled: tr.querySelector('.r-on').checked,
          name: tr.querySelector('.r-name').value.trim(),
          item_ids: tr.querySelector('.r-ids').value.trim(),
          currency: tr.querySelector('.r-cur').value || 'gold',
          price_mode: tr.querySelector('.r-pmode').value || 'unit',
          max_price: Math.max(0, parseInt(tr.querySelector('.r-price').value, 10) || 0),
          min_qty: Math.max(1, parseInt(tr.querySelector('.r-minq').value, 10) || 1),
          max_qty: Math.max(0, parseInt(tr.querySelector('.r-maxq').value, 10) || 0),
          options: tr.querySelector('.r-opts').value.trim(),
        }));

        const payload = {
          ...cur,
          name: document.getElementById('p-name').value.trim(),
          description: document.getElementById('p-desc').value.trim(),
          snipe_enabled: document.getElementById('p-snipe-on').checked,
          snipe_map_id: intInput('p-map', 84),
          snipe_npc_id: intInput('p-npcid', -1),
          snipe_npc_name: document.getElementById('p-npcname').value.trim(),
          snipe_menu_keyword: document.getElementById('p-menukw').value.trim(),
          snipe_menu_index: intInput('p-menuidx', -1),
          snipe_scan_mode: document.getElementById('p-scanmode').value || 'fast_packet',
          snipe_tabs: snipeTabs.length > 0 ? snipeTabs : [0, 1, 2, 3],
          snipe_page_mode: document.getElementById('p-pagemode').value || 'first',
          snipe_scan_delay_ms: Math.max(50, intInput('p-delay', 100)),
          snipe_post_buy_sec: Math.max(0, intInput('p-postbuy', 10)),
          snipe_skip_own_item: document.getElementById('p-skipown').checked,
          snipe_multi_mode: document.getElementById('p-multimode').value || 'stagger',
          snipe_anti_afk_mode: document.getElementById('p-antiafk').value || 'nudge',
          snipe_auto_skill: document.getElementById('p-autoskill').checked,
          snipe_skill_mode: document.getElementById('p-skmode').value || 'ids',
          snipe_skill_ids: document.getElementById('p-skids').value.trim(),
          snipe_rules: rules,
          zone_strategy: document.getElementById('p-zstrat').value || 'stay',
          fixed_zone_id: Math.max(0, intInput('p-zfixed', 0)),
          auto_bean_hp: Math.max(0, intInput('p-beanhp', 25)),
          auto_bean_mp: Math.max(0, intInput('p-beanmp', 20)),
          game_speed: Math.min(5, Math.max(1, parseFloat(document.getElementById('p-gspeed').value) || 1.0)),
          char_speed: Math.min(15, Math.max(4, intInput('p-cspeed', 9))),
          target_fps: Math.min(60, Math.max(8, intInput('p-fps', 20))),
          black_screen_vps: document.getElementById('p-black').checked,
          show_mob_graphics: false,
          show_char_graphics: document.getElementById('p-showchar').checked,
          horizontal_inventory: document.getElementById('p-horizinv').checked,
          headless_mode: document.getElementById('p-headless').checked,
        };
        await window.MX.api.SaveProfile(payload);
        window.MX.toast(`Đã lưu & áp dụng ngay "${payload.name}" (${rules.filter((x) => x.enabled).length} món săn)!`, 'ok');
        await window.MX.refreshBootstrap();
      } catch (err) {
        window.MX.toast(String(err), 'err');
      }
    };

    document.getElementById('btn-prof-del').onclick = async () => {
      if (!confirm(`Xóa bộ kèo "${cur.name}"?`)) return;
      try {
        await window.MX.api.DeleteProfile(cur.id);
        activeId = '';
        window.MX.toast('Đã xóa bộ kèo.');
        await window.MX.refreshBootstrap();
      } catch (err) {
        window.MX.toast(String(err), 'err');
      }
    };
  }

  return { render };
})();
