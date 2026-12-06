using System;
using System.Collections.Generic;
using System.Text.Json;
using Mod.Core;
using ModKit;

namespace Mod.KyGui;

public sealed partial class KyGuiPlugin
{
    private string[] _npcKeywords = { "ky gui", "ki gui", "king furry", "santa" };
    private string[] _menuKeywords = { "ky gui", "ki gui", "mua ban" };
    private int[] _compiledSkillIds = Array.Empty<int>();

    private long _lastReturnTownAt;
    private long _lastBeanUseAt;
    private long _xmapStartAt;
    private int _xmapTargetMap = -1;
    private long _lastZoneSwitchAt;
    private long _lastTeleNpcAt;
    private int _npcOpenStage; // 0=openMenu, 1=waitMenuConfirm, 2=waitShopPacket
    private long _npcMenuSentAt;
    private int _npcFailStreak;
    private long _lastAutoSkillAt;
    private int _skillRotateIdx;
    private static readonly MyVector EmptyAttackVec = new();

    private long _lastNudgeAt;
    private int _nudgeDir = 1;
    private long _lastJumpAt;
    private int _jumpAnchorY = -1;
    private int _jumpAnchorMap = -1;

    private void ParseKeywords(KyGuiProfile prof)
    {
        _npcKeywords = SplitNormKeywords(prof.SnipeNpcName, new[] { "ky gui", "ki gui", "king furry", "santa" });
        _menuKeywords = SplitNormKeywords(prof.SnipeMenuKeyword, new[] { "ky gui", "ki gui", "mua ban" });
    }

    private static string[] SplitNormKeywords(string raw, string[] fallback)
    {
        if (string.IsNullOrEmpty(raw)) return fallback;
        string[] parts = raw.Split(new[] { ';', ',' }, StringSplitOptions.RemoveEmptyEntries);
        var list = new List<string>(parts.Length);
        for (int i = 0; i < parts.Length; i++)
        {
            string norm = KyGuiRuleMatcher.NormalizeVN(parts[i].Trim());
            if (norm.Length > 0) list.Add(norm);
        }
        return list.Count > 0 ? list.ToArray() : fallback;
    }

    private int ResolveSnipeMapId()
    {
        if (_overrideMapId >= 0) return _overrideMapId;
        if (_profile.SnipeMapId >= 0) return _profile.SnipeMapId;
        return 84;
    }

    private bool StepTravelAndZone(global::Char me, long now)
    {
        int dstMap = ResolveSnipeMapId();
        if (TileMap.mapID != dstMap)
        {
            _shopInitialized = false;
            _npcOpenStage = 0;
            if (_xmapTargetMap != dstMap || _xmapStartAt == 0)
            {
                _xmapTargetMap = dstMap;
                _xmapStartAt = now;
            }
            else if (now - _xmapStartAt > 35000L)
            {
                MapRouter.Instance.Cancel();
                ClosePanelsAndMenuSafe();
                _xmapStartAt = now;
                _bridge?.SendEvent("snipe_log", $"Xmap tới Map {dstMap} quá 35s → tự reset lộ trình");
            }
            SetState("TRAVEL", $"Đang Xmap tới Map Ký Gửi ({dstMap})");
            MapRouter.Instance.GoTo(dstMap);
            return true;
        }

        if (MapRouter.Instance.IsBusy) MapRouter.Instance.Cancel();
        _xmapStartAt = 0;
        _xmapTargetMap = -1;

        bool isFixed = _overrideZoneMode == "fixed" || (_overrideZoneMode == "profile" && _profile.ZoneStrategy == "fixed");
        int targetZone = _overrideZoneMode == "fixed" ? _overrideZoneId : _profile.FixedZoneId;
        if (isFixed && targetZone >= 0 && TileMap.zoneID != targetZone)
        {
            if (now - _lastZoneSwitchAt >= 5000L)
            {
                _lastZoneSwitchAt = now;
                _shopInitialized = false;
                Service.gI().requestChangeZone(targetZone, -1);
                SetState("TRAVEL", $"Chuyển sang Khu {targetZone}...");
            }
            return true;
        }
        return false;
    }

    private Npc FindKyGuiNpc()
    {
        if (GameScr.vNpc == null || GameScr.vNpc.size() == 0) return null;
        if (_profile.SnipeNpcId >= 0)
        {
            for (int i = 0; i < GameScr.vNpc.size(); i++)
            {
                var npc = (Npc)GameScr.vNpc.elementAt(i);
                if (npc?.template != null && npc.template.npcTemplateId == _profile.SnipeNpcId) return npc;
            }
        }
        for (int i = 0; i < GameScr.vNpc.size(); i++)
        {
            var npc = (Npc)GameScr.vNpc.elementAt(i);
            if (npc?.template == null || string.IsNullOrEmpty(npc.template.name)) continue;
            string norm = KyGuiRuleMatcher.NormalizeVN(npc.template.name);
            for (int k = 0; k < _npcKeywords.Length; k++)
                if (norm.Contains(_npcKeywords[k])) return npc;
        }
        for (int i = 0; i < GameScr.vNpc.size(); i++)
        {
            var npc = (Npc)GameScr.vNpc.elementAt(i);
            if (npc?.template != null && npc.template.npcTemplateId == 28) return npc;
        }
        return null;
    }

    private void StepOpenNpcShop(global::Char me, long now)
    {
        Npc npc = FindKyGuiNpc();
        if (npc == null)
        {
            SetState("OPEN_NPC", $"Không thấy NPC Ký Gửi tại Map {TileMap.mapID}...");
            return;
        }

        int dx = System.Math.Abs(me.cx - npc.cx);
        int dy = System.Math.Abs(me.cy - npc.cy);
        if (dx > 50 || dy > 80)
        {
            if (now - _lastTeleNpcAt >= 600L)
            {
                _lastTeleNpcAt = now;
                me.cx = npc.cx;
                me.cy = npc.cy;
                _jumpAnchorY = npc.cy;
                _jumpAnchorMap = TileMap.mapID;
                Service.gI().charMove();
            }
            SetState("OPEN_NPC", $"Đang áp sát NPC {npc.template.name}...");
            return;
        }

        if (_npcOpenStage == 0)
        {
            if (GameCanvas.menu != null && GameCanvas.menu.showMenu)
            {
                _npcOpenStage = 1;
            }
            else
            {
                if (now - _npcMenuSentAt < 250L) return;
                _npcMenuSentAt = now;
                _lastScanSentAt = now;
                Service.gI().openMenu(npc.template.npcTemplateId);
                _npcOpenStage = 1;
                SetState("OPEN_NPC", $"Mở menu NPC {npc.template.name}...");
                return;
            }
        }

        if (_npcOpenStage == 1)
        {
            if (GameCanvas.menu != null && GameCanvas.menu.showMenu && GameCanvas.menu.menuItems != null && GameCanvas.menu.menuItems.size() > 0)
            {
                int pickIdx = PickMenuOptionIndex(GameCanvas.menu.menuItems);
                if (pickIdx >= 0)
                {
                    _npcMenuSentAt = now;
                    _lastScanSentAt = now;
                    Service.gI().confirmMenu((short)npc.template.npcTemplateId, (sbyte)pickIdx);
                    GameCanvas.menu.doCloseMenu();
                    _npcOpenStage = 2;
                    SetState("OPEN_NPC", "Đang mở Cửa Hàng Ký Gửi...");
                    return;
                }
                GameCanvas.menu.doCloseMenu();
                _npcOpenStage = 0;
                _npcFailStreak++;
                return;
            }
            if (now - _npcMenuSentAt >= 2000L)
            {
                _npcOpenStage = 0;
                _npcFailStreak++;
                ClosePanelsAndMenuSafe();
            }
            return;
        }

        if (_npcOpenStage == 2 && now - _npcMenuSentAt >= 3000L)
        {
            _npcOpenStage = 0;
            _npcFailStreak++;
            ClosePanelsAndMenuSafe();
            if (_npcFailStreak >= 5)
            {
                _npcFailStreak = 0;
                _bridge?.SendEvent("snipe_log", "Mở shop Ký Gửi quá 5 lần chưa có gói -44 — kiểm tra lại Map/NPC/Menu!");
            }
        }
    }

    private int PickMenuOptionIndex(MyVector menuItems)
    {
        int count = menuItems.size();
        if (count == 0) return -1;
        if (_profile.SnipeMenuIndex >= 0 && _profile.SnipeMenuIndex < count) return _profile.SnipeMenuIndex;
        for (int i = 0; i < count; i++)
        {
            var cmd = (Command)menuItems.elementAt(i);
            if (cmd == null || string.IsNullOrEmpty(cmd.caption)) continue;
            string norm = KyGuiRuleMatcher.NormalizeVN(cmd.caption);
            if (norm.Contains("tu choi") || norm.Contains("huong dan") || norm.Contains("dong")) continue;
            for (int k = 0; k < _menuKeywords.Length; k++)
                if (norm.Contains(_menuKeywords[k])) return i;
        }
        return count >= 2 ? 1 : 0;
    }

    private void StepAntiAfk(global::Char me, long now)
    {
        if (me.meDead || me.isLockMove || global::Char.isLoadingMap || GameScr.isChangeZone || MapRouter.Instance.IsBusy) return;
        string mode = (_profile.SnipeAntiAfkMode ?? "nudge").Trim().ToLowerInvariant();
        if (mode == "off" || mode == "none") return;

        if (mode == "jump")
        {
            if (_jumpAnchorMap != TileMap.mapID || _jumpAnchorY <= 0)
            {
                _jumpAnchorMap = TileMap.mapID;
                _jumpAnchorY = me.cy;
            }
            if (now - _lastJumpAt < 500L) return;
            _lastJumpAt = now;
            me.vMovePoints?.removeAllElements();
            me.currentMovePoint = null;
            me.cy = (me.cy == _jumpAnchorY) ? (_jumpAnchorY - 50) : _jumpAnchorY;
            Service.gI().charMove();
            return;
        }

        if (now - _lastNudgeAt < 10000L) return;
        _lastNudgeAt = now;
        if (TileMap.tileTypeAt(me.cx + me.chw, me.cy - me.chh, 4)) me.cx -= 1;
        else if (TileMap.tileTypeAt(me.cx - me.chw - 1, me.cy - me.chh, 8)) me.cx += 1;
        else
        {
            if (_nudgeDir == 0) _nudgeDir = 1;
            me.cx += _nudgeDir;
            _nudgeDir = _nudgeDir < 1 ? 1 : -1;
        }
        Service.gI().charMove();
    }

    private void StepAutoSkill(global::Char me, long now)
    {
        if (!_profile.SnipeAutoSkill || me.vSkill == null || me.vSkill.size() == 0) return;
        if (now - _lastAutoSkillAt < 1800L) return;
        bool useAll = string.Equals(_profile.SnipeSkillMode, "all", StringComparison.OrdinalIgnoreCase);
        if (!useAll && _compiledSkillIds.Length == 0) return;

        int count = me.vSkill.size();
        for (int step = 0; step < count; step++)
        {
            int idx = (_skillRotateIdx + step) % count;
            var sk = (Skill)me.vSkill.elementAt(idx);
            if (sk?.template == null) continue;
            if (sk.coolDown > 0 && now - sk.lastTimeUseThisSkill < sk.coolDown) continue;
            if (me.cMP < sk.manaUse) continue;

            int tplId = sk.template.id;
            if (!useAll)
            {
                bool allowed = false;
                for (int k = 0; k < _compiledSkillIds.Length; k++)
                    if (_compiledSkillIds[k] == tplId) { allowed = true; break; }
                if (!allowed) continue;
            }
            me.myskill = sk;
            Service.gI().selectSkill(tplId);
            if (sk.template.type == 3 || tplId is 8 or 19 or 6 or 14 or 21 or 24)
                Service.gI().sendPlayerAttack(EmptyAttackVec, EmptyAttackVec, -1);
            else
                GameScr.gI().doSelectSkill(sk, true);
            sk.lastTimeUseThisSkill = now;
            _lastAutoSkillAt = now;
            _skillRotateIdx = (idx + 1) % count;
            return;
        }
    }

    private void DrainBridgeCommands(long nowMs)
    {
        if (_bridge == null) return;
        while (_bridge.TryDequeueCommand(out var cmd))
        {
            switch (cmd.Cmd)
            {
                case "profile_update":
                    if (!string.IsNullOrEmpty(cmd.RawDataJson))
                    {
                        try
                        {
                            using var doc = JsonDocument.Parse(cmd.RawDataJson);
                            ApplyProfile(KyGuiProfile.FromJson(doc.RootElement));
                        }
                        catch { }
                    }
                    break;
                case "snipe_dispatch":
                    ApplyDispatchFromJson(cmd.RawDataJson);
                    break;
                case "pause":
                    _paused = true;
                    ResetActiveSnipe();
                    SetState("PAUSED", "Tạm dừng theo lệnh QLTK");
                    break;
                case "resume":
                    _paused = false;
                    SetState("SCANNING", "Tiếp tục KS Ký Gửi");
                    break;
                case "switch_zone":
                    if (!string.IsNullOrEmpty(cmd.RawDataJson))
                    {
                        try
                        {
                            using var doc = JsonDocument.Parse(cmd.RawDataJson);
                            if (doc.RootElement.TryGetProperty("zone_id", out var z) && z.TryGetInt32(out int zid) && zid >= 0)
                            {
                                _shopInitialized = false;
                                Service.gI().requestChangeZone(zid, -1);
                            }
                        }
                        catch { }
                    }
                    break;
                case "toggle_black_screen":
                    _profile.BlackScreenVps = !_profile.BlackScreenVps;
                    ApplyGraphicsSettings();
                    break;
                case "toggle_char_graphics":
                    _profile.ShowCharGraphics = !_profile.ShowCharGraphics;
                    break;
                case "toggle_inventory_mode":
                    _profile.HorizontalInventory = !_profile.HorizontalInventory;
                    break;
                case "set_privacy":
                    if (!string.IsNullOrEmpty(cmd.RawDataJson))
                    {
                        try
                        {
                            using var doc = JsonDocument.Parse(cmd.RawDataJson);
                            if (doc.RootElement.TryGetProperty("enabled", out var en))
                                _privacyMode = en.ValueKind == JsonValueKind.True;
                        }
                        catch { }
                    }
                    break;
                case "trim_memory":
                    GC.Collect();
                    break;
                case "captcha_answer":
                    ApplyCaptchaAnswer(cmd.RawDataJson);
                    break;
                case "exit":
                    try { Session_ME.gI().close(); } catch { }
                    try { Session_ME2.gI().close(); } catch { }
                    Environment.Exit(0);
                    break;
            }
        }
    }

    private void ApplyDispatchFromJson(string rawJson)
    {
        if (string.IsNullOrEmpty(rawJson)) return;
        try
        {
            using var doc = JsonDocument.Parse(rawJson);
            var root = doc.RootElement;
            int stagger = root.TryGetProperty("stagger_offset_ms", out var s) && s.TryGetInt32(out int sv) ? sv : 0;
            int slot = root.TryGetProperty("slot_index", out var sl) && sl.TryGetInt32(out int slv) ? slv : 0;
            int grp = root.TryGetProperty("group_size", out var g) && g.TryGetInt32(out int gv) ? gv : 1;
            int[] tabs = null;
            if (root.TryGetProperty("assigned_tabs", out var arr) && arr.ValueKind == JsonValueKind.Array)
            {
                var list = new List<int>();
                foreach (var it in arr.EnumerateArray())
                    if (it.TryGetInt32(out int tv)) list.Add(tv);
                tabs = list.ToArray();
            }
            ApplyDispatch(tabs, stagger, slot, grp);
        }
        catch { }
    }

    private void ApplyCaptchaAnswer(string rawJson)
    {
        if (string.IsNullOrEmpty(rawJson)) return;
        try
        {
            using var doc = JsonDocument.Parse(rawJson);
            var root = doc.RootElement;
            string ans = root.TryGetProperty("answer", out var a) ? (a.GetString() ?? "") : "";
            if (!string.IsNullOrEmpty(ans))
            {
                for (int i = 0; i < ans.Length; i++)
                    Service.gI().mobCapcha(ans[i]);
            }
        }
        catch { }
    }

    private void PushTelemetry(global::Char me)
    {
        if (_bridge == null || !_bridge.IsConnected) return;
        int zonePlayers = GameScr.vCharInMap != null ? GameScr.vCharInMap.size() + 1 : 1;
        _bridge.SendTelemetry(new KyGuiTelemetry
        {
            CharId = me.charID,
            CharName = me.cName ?? "",
            Gender = me.cgender,
            MapId = TileMap.mapID,
            MapName = TileMap.mapName ?? "",
            ZoneId = TileMap.zoneID,
            ZonePlayers = zonePlayers,
            ZoneMax = 15,
            CX = me.cx,
            CY = me.cy,
            HP = me.cHP,
            HPMax = me.cHPFull,
            MP = me.cMP,
            MPMax = me.cMPFull,
            Power = me.cPower,
            Gold = me.xu,
            Gem = me.luong,
            GemLock = me.luongKhoa,
            BagUsed = GetBagUsed(me),
            BagMax = GetBagMax(me),
            BoxUsed = GetBoxUsed(me),
            BoxMax = GetBoxMax(me),
            FsmState = _fsmState,
            StatusText = _statusText,
            Paused = _paused,
            BlackScreen = _profile.BlackScreenVps,
            ActiveProxy = ModConfig.ProxySpec ?? "",
            SnipeScanCount = _scanCount,
            SnipeBoughtCount = _boughtCount,
            SnipeSpentGold = _spentGold,
            SnipeSpentGem = _spentGem,
            SnipeLastItem = _lastBoughtSummary,
            SnipeLastScanMs = _lastScanLatencyMs,
            SnipeAssignedTabs = _assignedTabsLabel,
            SnipeStaggerMs = _staggerOffsetMs,
            SnipeCooldownSec = _cooldownRemainSec
        });
    }

    private void ApplyGraphicsSettings()
    {
        ModConfig.LowGraphic = _profile.BlackScreenVps;
        if (_profile.TargetFps >= 8) ModConfig.TargetFps = _profile.TargetFps;
    }

    private static void ClosePanelsAndMenuSafe()
    {
        try
        {
            if (GameCanvas.menu != null && GameCanvas.menu.showMenu) GameCanvas.menu.doCloseMenu();
            if (ChatPopup.currChatPopup != null) ChatPopup.currChatPopup = null;
        }
        catch { }
    }

    private static int GetBagMax(global::Char me) => me.arrItemBag?.Length ?? 20;
    private static int GetBagUsed(global::Char me)
    {
        if (me.arrItemBag == null) return 0;
        int n = 0;
        for (int i = 0; i < me.arrItemBag.Length; i++) if (me.arrItemBag[i] != null) n++;
        return n;
    }
    private static int GetBagFree(global::Char me) => System.Math.Max(0, GetBagMax(me) - GetBagUsed(me));
    private static int GetBoxMax(global::Char me) => me.arrItemBox?.Length ?? 0;
    private static int GetBoxUsed(global::Char me)
    {
        if (me.arrItemBox == null) return 0;
        int n = 0;
        for (int i = 0; i < me.arrItemBox.Length; i++) if (me.arrItemBox[i] != null) n++;
        return n;
    }

    private static string FormatMoneyShort(long v)
    {
        if (v >= 1_000_000_000L) return (v / 1_000_000_000.0).ToString("0.##") + "Tỷ";
        if (v >= 1_000_000L) return (v / 1_000_000.0).ToString("0.##") + "Tr";
        if (v >= 1_000L) return (v / 1_000L) + "k";
        return v.ToString();
    }
}
