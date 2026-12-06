using System;
using System.Collections.Generic;
using System.Text;
using Mod.Core;
using ModKit;

namespace Mod.KyGui;

/// <summary>
/// Clean-room 0ms packet-level KyGui Snipe plugin for .NET 10 NroClient250.
/// Hooks OnShopReceived(2) and OnKyGuiPageReceived to fire Service.kigui(3) inside the same tick.
/// </summary>
public sealed partial class KyGuiPlugin : ModPluginBase
{
    public static readonly KyGuiPlugin Instance = new KyGuiPlugin();
    public override string Name => "MOD X Auto KS KiGui v2.5.0";

    private KyGuiBridge _bridge;
    private KyGuiProfile _profile = new();
    private CompiledSnipeRule[] _compiledRules = Array.Empty<CompiledSnipeRule>();
    private int[] _assignedTabs = { 0, 1, 2, 3 };
    private string _assignedTabsLabel = "1,2,3,4";
    private int _staggerOffsetMs;
    private int _groupSize = 1;
    private int _slotIndex;

    private string _accountId = "";
    private string _username = "";
    private int _overrideMapId = -1;
    private string _overrideZoneMode = "profile";
    private int _overrideZoneId;
    private bool _privacyMode;
    private bool _paused;
    private bool _isAuto = true;
    private string _fsmState = "LOGIN";
    private string _statusText = "Đang đăng nhập...";

    private long _scanCount;
    private int _boughtCount;
    private long _spentGold;
    private int _spentGem;
    private string _lastBoughtSummary = "";
    private long _lastScanLatencyMs;
    private int _cooldownRemainSec;

    private bool _shopInitialized;
    private long _lastScanSentAt;
    private long _lastShopPacketAt;
    private long _nextScanAt;
    private int _scanCursor;
    private bool _forceReopenOnce;

    private struct PendingBuy
    {
        public bool Active;
        public SnipeMatchHit Hit;
        public long SentAt;
        public long GoldBefore;
        public int GemBefore;
        public int BagBefore;
    }

    private PendingBuy _pendingBuy;
    private readonly Dictionary<int, long> _boughtBlacklist = new();
    private readonly List<int> _pruneKeys = new(16);

    private long _cooldownUntil;
    private long _lastLimitCheckAt;
    private bool _limitNotified;
    private string _limitReason = "";
    private long _lastTelemetryAt;
    private long _lastLoginHbAt;
    private string _pendingCaptchaReqId = "";

    public override void OnInit(Win32Host host)
    {
        _accountId = ModConfig.AccountId;
        if (string.IsNullOrEmpty(_accountId)) _accountId = ModConfig.GetExtra("accountId", "");
        _username = ModConfig.Username;
        _overrideMapId = ModConfig.GetExtraInt("mapId", -1);
        _overrideZoneMode = ModConfig.GetExtra("zoneMode", "profile");
        _overrideZoneId = ModConfig.GetExtraInt("zoneId", 0);
        _privacyMode = ModConfig.GetExtraBool("privacy", false);

        string profFile = ModConfig.GetExtra("profileFile", "");
        if (!string.IsNullOrEmpty(profFile))
            ApplyProfile(KyGuiProfile.LoadFromFile(profFile));
        else
            ApplyProfile(new KyGuiProfile());

        int port = ModConfig.IpcPort > 0 ? ModConfig.IpcPort : 20296;
        if (!string.IsNullOrEmpty(_accountId))
        {
            _bridge = new KyGuiBridge(_accountId, _username, port);
            _bridge.Start();
        }
    }

    public override void OnShutdown()
    {
        _bridge?.Stop();
    }

    public override void OnDisconnected(bool isMainSession)
    {
        if (!isMainSession) return;
        _shopInitialized = false;
        _pendingBuy.Active = false;
        _npcOpenStage = 0;
        _npcMenuSentAt = 0;
        _xmapStartAt = 0;
        _forceReopenOnce = false;
        _jumpAnchorY = -1;
        _jumpAnchorMap = -1;
    }

    public override void OnTick(int frameTick, long nowMs)
    {
        DrainBridgeCommands(nowMs);

        var me = global::Char.myCharz();
        bool inGame = me != null && !string.IsNullOrEmpty(me.cName) && GameCanvas.currentScreen is GameScr;
        if (!inGame)
        {
            if (nowMs - _lastLoginHbAt >= 5000L)
            {
                _lastLoginHbAt = nowMs;
                _bridge?.SendEvent("login_heartbeat", _statusText);
            }
            return;
        }

        if (_paused || !_isAuto)
        {
            ResetActiveSnipe();
            SetState("PAUSED", "Đã tạm dừng");
        }
        else
        {
            FastTick(me, nowMs);
        }

        if (nowMs - _lastTelemetryAt >= 1000L)
        {
            _lastTelemetryAt = nowMs;
            PushTelemetry(me);
        }
    }

    public override void OnShopReceived(sbyte shopType)
    {
        if (shopType != 2) return;
        try
        {
            long now = mSystem.currentTimeMillis();
            _shopInitialized = true;
            _lastShopPacketAt = now;
            _forceReopenOnce = false;
            _npcOpenStage = 0;
            if (_lastScanSentAt > 0 && now >= _lastScanSentAt && now - _lastScanSentAt < 10000L)
                _lastScanLatencyMs = now - _lastScanSentAt;
            _scanCount++;

            if (!CanSnipeNow(now)) return;
            var me = global::Char.myCharz();
            if (me == null || me.arrItemShop == null) return;

            for (int i = 0; i < _assignedTabs.Length; i++)
            {
                int tab = _assignedTabs[i];
                if (tab >= 0 && tab < me.arrItemShop.Length)
                {
                    if (ScanItemArrayAndBuyImmediate(me, me.arrItemShop[tab], now)) return;
                }
            }
        }
        catch { }
    }

    public override void OnKyGuiPageReceived(sbyte tabIndex, int maxPage, int currPage)
    {
        try
        {
            long now = mSystem.currentTimeMillis();
            _shopInitialized = true;
            _lastShopPacketAt = now;
            if (_lastScanSentAt > 0 && now >= _lastScanSentAt && now - _lastScanSentAt < 10000L)
                _lastScanLatencyMs = now - _lastScanSentAt;
            _scanCount++;

            if (!CanSnipeNow(now)) return;
            var me = global::Char.myCharz();
            if (me == null || me.arrItemShop == null) return;
            if (tabIndex >= 0 && tabIndex < me.arrItemShop.Length)
                ScanItemArrayAndBuyImmediate(me, me.arrItemShop[tabIndex], now);
        }
        catch { }
    }

    public override void OnServerInfo(string message) => HandleServerText(message);
    public override void OnDialog(string message) => HandleServerText(message);

    public override void OnCaptchaImage(byte[] pngBytes, string keyHint)
    {
        if (pngBytes == null || pngBytes.Length == 0 || _bridge == null) return;
        _pendingCaptchaReqId = Guid.NewGuid().ToString("N");
        _bridge.SendCaptcha(_pendingCaptchaReqId, Convert.ToBase64String(pngBytes), keyHint ?? "");
    }

    private void ApplyProfile(KyGuiProfile prof)
    {
        _profile = prof ?? new KyGuiProfile();
        _compiledRules = KyGuiRuleMatcher.CompileRules(_profile.SnipeRules);
        if (_groupSize <= 1) ApplyTabsInternal(_profile.SnipeTabs);
        _limitNotified = false;
        _limitReason = "";
        _scanCursor = 0;
        _compiledSkillIds = KyGuiRuleMatcher.ParseIntList(_profile.SnipeSkillIds);
        ParseKeywords(_profile);
        ApplyGraphicsSettings();
    }

    private void ApplyDispatch(int[] tabs, int staggerMs, int slotIndex, int groupSize)
    {
        _staggerOffsetMs = staggerMs > 0 ? staggerMs : 0;
        _slotIndex = slotIndex >= 0 ? slotIndex : 0;
        _groupSize = groupSize > 0 ? groupSize : 1;
        if (tabs != null && tabs.Length > 0) ApplyTabsInternal(tabs);
        else ApplyTabsInternal(_profile.SnipeTabs);
        _scanCursor = 0;
    }

    private void ApplyTabsInternal(List<int> tabs)
    {
        if (tabs == null || tabs.Count == 0) { ApplyTabsInternal(new[] { 0, 1, 2, 3 }); return; }
        ApplyTabsInternal(tabs.ToArray());
    }

    private void ApplyTabsInternal(int[] tabs)
    {
        var clean = new List<int>(4);
        if (tabs != null)
        {
            for (int i = 0; i < tabs.Length; i++)
            {
                int t = tabs[i];
                if (t >= 0 && t <= 3 && !clean.Contains(t)) clean.Add(t);
            }
        }
        if (clean.Count == 0) { clean.Add(0); clean.Add(1); clean.Add(2); clean.Add(3); }
        clean.Sort();
        _assignedTabs = clean.ToArray();
        var sb = new StringBuilder(16);
        for (int i = 0; i < _assignedTabs.Length; i++)
        {
            if (i > 0) sb.Append(',');
            sb.Append(_assignedTabs[i] + 1);
        }
        _assignedTabsLabel = sb.ToString();
    }

    private void ResetActiveSnipe()
    {
        _npcOpenStage = 0;
        _pendingBuy.Active = false;
        _cooldownRemainSec = 0;
    }

    private void SetState(string state, string status)
    {
        _fsmState = state;
        _statusText = status;
    }

    private bool CanSnipeNow(long now)
    {
        if (!_isAuto || _paused || !_profile.SnipeEnabled) return false;
        if (_compiledRules.Length == 0) return false;
        if (_pendingBuy.Active || now < _cooldownUntil) return false;
        return true;
    }

    private bool ScanItemArrayAndBuyImmediate(global::Char me, Item[] arr, long now)
    {
        if (arr == null || arr.Length == 0) return false;
        int bagFree = GetBagFree(me);
        if (bagFree <= 0) return false;

        PruneBlacklist(now);
        for (int i = 0; i < arr.Length; i++)
        {
            Item it = arr[i];
            if (it == null || it.template == null) continue;
            if (_boughtBlacklist.TryGetValue(it.itemId, out long until) && now < until) continue;

            if (KyGuiRuleMatcher.TryMatchItem(it, _compiledRules, _profile.SnipeSkipOwnItem, me.xu, me.luong, bagFree, out var hit))
            {
                _boughtBlacklist[hit.ItemId] = now + 15000L;
                _pendingBuy = new PendingBuy
                {
                    Active = true,
                    Hit = hit,
                    SentAt = now,
                    GoldBefore = me.xu,
                    GemBefore = me.luong,
                    BagBefore = GetBagUsed(me)
                };
                Service.gI().kigui(3, hit.ItemId, hit.MoneyType, hit.TotalPrice, -1);
                SetState("BUY_PENDING", $"⚡ Đang chốt mua [{hit.TemplateId}] {hit.ItemName} x{hit.Quantity}...");
                return true;
            }
        }
        return false;
    }

    private void HandleServerText(string raw)
    {
        if (string.IsNullOrEmpty(raw)) return;
        string low = KyGuiRuleMatcher.NormalizeVN(raw);
        long now = mSystem.currentTimeMillis();

        if (low.Contains("bao tri") || low.Contains("may chu dang bao tri") || low.Contains("server bao tri"))
        {
            if (low.Contains("1 phut") || low.Contains("30 giay") || low.Contains("sap bao tri") || low.Contains("dang bao tri"))
                _bridge?.SendEvent("server_maintenance", "imminent|" + raw.Trim());
            else
                _bridge?.SendEvent("maint_notice", raw.Trim());
        }
        else if (low.Contains("tai khoan hoac mat khau") || low.Contains("tai khoan bi khoa") || low.Contains("sai mat khau"))
        {
            _bridge?.SendEvent("fatal_error", raw.Trim());
        }

        if (_pendingBuy.Active)
        {
            if (low.Contains("mua thanh cong") || low.Contains("ban da mua") || low.Contains("da mua vat pham") ||
                (low.Contains("nhan duoc") && !low.Contains("tu ban vat pham")))
            {
                ConfirmBuySuccess(now);
                return;
            }
            if (low.Contains("khong ton tai") || low.Contains("da duoc mua") || low.Contains("da ban") ||
                low.Contains("khong tim thay") || low.Contains("het hang") || low.Contains("da bi huy"))
            {
                var miss = _pendingBuy.Hit;
                _pendingBuy.Active = false;
                _bridge?.SendEvent("snipe_log", $"Trượt kèo [{miss.TemplateId}] {miss.ItemName} ({raw.Trim()})");
                SetState("SCANNING", "Trượt kèo (người khác mua trước) — quét tiếp...");
                return;
            }
        }

        if (low.Contains("hanh trang day") || low.Contains("khong du o trong") || low.Contains("it nhat 1 o trong") || low.Contains("trang da day"))
        {
            _pendingBuy.Active = false;
            EnterLimitPaused("Hành trang đã đầy — cần dọn túi");
        }
        else if (_pendingBuy.Active && (low.Contains("khong du vang") || low.Contains("khong du ngoc")))
        {
            _pendingBuy.Active = false;
            EnterLimitPaused(raw.Trim());
        }
    }

    private void ConfirmBuySuccess(long now)
    {
        var hit = _pendingBuy.Hit;
        _pendingBuy.Active = false;
        _boughtCount++;
        if (hit.MoneyType == 1) _spentGem += hit.TotalPrice;
        else _spentGold += hit.TotalPrice;

        string curTxt = hit.MoneyType == 1 ? "ngọc" : "vàng";
        _lastBoughtSummary = $"[{hit.TemplateId}] {hit.ItemName} x{hit.Quantity} · {FormatMoneyShort(hit.TotalPrice)} {curTxt}";
        _bridge?.SendSnipeBought(_lastBoughtSummary, hit);

        int pauseSec = _profile.SnipePostBuySec;
        if (pauseSec > 0)
        {
            _cooldownUntil = now + pauseSec * 1000L;
            _cooldownRemainSec = pauseSec;
            SetState("COOLDOWN", $"🎯 Đã húp {_lastBoughtSummary} · nghỉ {pauseSec}s");
        }
        else
        {
            _cooldownUntil = 0;
            _cooldownRemainSec = 0;
            SetState("SCANNING", $"🎯 Đã húp {_lastBoughtSummary} · quét tiếp!");
        }
    }

    private void EnterLimitPaused(string reason)
    {
        _limitReason = reason;
        SetState("PAUSED_LIMIT", reason);
        if (!_limitNotified)
        {
            _limitNotified = true;
            _bridge?.SendEvent("snipe_limit", reason);
        }
    }

    private void FastTick(global::Char me, long now)
    {
        if (!_profile.SnipeEnabled)
        {
            ResetActiveSnipe();
            SetState("IDLE", "Chưa bật KS Ký Gửi trong Profile");
            return;
        }
        if (_compiledRules.Length == 0)
        {
            ResetActiveSnipe();
            SetState("IDLE", "Chưa có Rule săn đồ nào được bật");
            return;
        }

        if (me.meDead || me.cHP <= 0)
        {
            _shopInitialized = false;
            _pendingBuy.Active = false;
            SetState("DEAD", "Nhân vật chết — đang hồi sinh về nhà");
            if (_lastReturnTownAt == 0 || now - _lastReturnTownAt >= 1500L)
            {
                _lastReturnTownAt = now;
                Service.gI().returnTownFromDead();
            }
            return;
        }

        if (me.cHPFull > 0 && me.cMPFull > 0 && now - _lastBeanUseAt >= 2000L)
        {
            if (me.cHP * 100 <= me.cHPFull * _profile.AutoBeanHp || me.cMP * 100 <= me.cMPFull * _profile.AutoBeanMp)
            {
                _lastBeanUseAt = now;
                GameOps.UseBean();
            }
        }

        if (_pendingBuy.Active)
        {
            bool moneyDropped = (_pendingBuy.Hit.MoneyType == 0 && me.xu <= _pendingBuy.GoldBefore - _pendingBuy.Hit.TotalPrice) ||
                                (_pendingBuy.Hit.MoneyType == 1 && me.luong <= _pendingBuy.GemBefore - _pendingBuy.Hit.TotalPrice);
            bool bagGrew = GetBagUsed(me) > _pendingBuy.BagBefore;
            if (moneyDropped || bagGrew)
            {
                ConfirmBuySuccess(now);
                return;
            }
            if (now - _pendingBuy.SentAt >= 2500L)
            {
                _pendingBuy.Active = false;
                SetState("SCANNING", "Hết chờ xác nhận mua — quét tiếp...");
            }
            return;
        }

        if (now - _lastLimitCheckAt >= 2000L)
        {
            _lastLimitCheckAt = now;
            if (GetBagFree(me) <= 0)
            {
                EnterLimitPaused($"Hành trang đã đầy ({GetBagUsed(me)}/{GetBagMax(me)})");
                return;
            }
            if (!KyGuiRuleMatcher.HasAnyAffordableRule(_compiledRules, me.xu, me.luong))
            {
                EnterLimitPaused("Hết Vàng/Ngọc để mua các Rule đang bật");
                return;
            }
            if (_limitNotified) { _limitNotified = false; _limitReason = ""; }
        }
        if (_limitNotified) { SetState("PAUSED_LIMIT", _limitReason); return; }

        if (now < _cooldownUntil)
        {
            StepAntiAfk(me, now);
            _cooldownRemainSec = (int)((_cooldownUntil - now + 999L) / 1000L);
            SetState("COOLDOWN", $"🎯 Nghỉ sau mua còn {_cooldownRemainSec}s · {_lastBoughtSummary}");
            return;
        }
        _cooldownRemainSec = 0;

        if (StepTravelAndZone(me, now)) return;

        StepAntiAfk(me, now);
        StepAutoSkill(me, now);

        bool useReopenNpc = string.Equals(_profile.SnipeScanMode, "reopen_npc", StringComparison.OrdinalIgnoreCase);
        bool hasArrShop = me.arrItemShop != null && GameCanvas.panel != null && GameCanvas.panel.maxPageShop != null;
        if (!_shopInitialized || !hasArrShop || _forceReopenOnce)
        {
            StepOpenNpcShop(me, now);
            return;
        }

        if (!useReopenNpc && _lastScanSentAt > _lastShopPacketAt && now - _lastScanSentAt >= 2500L)
        {
            _forceReopenOnce = true;
            _shopInitialized = false;
            _npcOpenStage = 0;
            SetState("OPEN_NPC", "Làm mới phiên Ký Gửi (mở lại NPC)...");
            return;
        }

        if (now < _nextScanAt) return;
        int delay = System.Math.Max(50, _profile.SnipeScanDelayMs);
        _nextScanAt = ComputeNextScanTime(now, delay, _staggerOffsetMs, _groupSize);

        if (useReopenNpc)
        {
            _forceReopenOnce = true;
            _npcOpenStage = 0;
            StepOpenNpcShop(me, now);
            return;
        }
        SendNextFastScanPacket(now);
    }

    public static long ComputeNextScanTime(long now, int delayMs, int staggerMs, int groupSize)
    {
        if (staggerMs <= 0 || groupSize <= 1) return now + delayMs;
        long period = delayMs;
        long phase = staggerMs % period;
        long slot = ((now - phase) / period + 1L) * period + phase;
        if (slot - now < 35L) slot += period;
        return slot;
    }

    private void SendNextFastScanPacket(long now)
    {
        if (_assignedTabs.Length == 0) return;
        string pageMode = (_profile.SnipePageMode ?? "first").Trim().ToLowerInvariant();
        int slotsPerTab = pageMode == "both" ? 2 : 1;
        int totalSlots = _assignedTabs.Length * slotsPerTab;
        int idx = _scanCursor % totalSlots;
        _scanCursor = (_scanCursor + 1) % totalSlots;

        int tab = _assignedTabs[idx / slotsPerTab];
        int sub = idx % slotsPerTab;
        int maxP = 1;
        if (GameCanvas.panel?.maxPageShop != null && tab < GameCanvas.panel.maxPageShop.Length)
            maxP = System.Math.Max(1, GameCanvas.panel.maxPageShop[tab]);

        int page = pageMode == "last" ? maxP - 1 : (pageMode == "both" && sub == 1 && maxP > 1 ? maxP - 1 : 0);
        _lastScanSentAt = now;
        Service.gI().kigui(4, -1, (sbyte)tab, page, -1);
        SetState("SCANNING", $"⚡ Quét Tab {tab + 1} · Tr.{page + 1}/{maxP} ({_profile.SnipeScanDelayMs}ms)");
    }

    private void PruneBlacklist(long now)
    {
        if (_boughtBlacklist.Count == 0) return;
        _pruneKeys.Clear();
        foreach (var kv in _boughtBlacklist)
        {
            if (now >= kv.Value) _pruneKeys.Add(kv.Key);
        }
        for (int i = 0; i < _pruneKeys.Count; i++) _boughtBlacklist.Remove(_pruneKeys[i]);
    }
}
