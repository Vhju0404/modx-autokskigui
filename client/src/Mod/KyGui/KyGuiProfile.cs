using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text.Json;

namespace Mod.KyGui;

public sealed class SnipeRuleData
{
    public string Id = "";
    public bool Enabled = true;
    public string Name = "";
    public string ItemIds = "";
    public string Currency = "gold";   // gold | gem | any
    public string PriceMode = "unit";  // unit | total
    public long MaxPrice;
    public int MinQty = 1;
    public int MaxQty;
    public string Options = "";
}

public sealed class KyGuiProfile
{
    public string Id = "prof_ks_fast";
    public string Name = "Mặc định";

    public bool SnipeEnabled = true;
    public int SnipeMapId = 84;
    public int SnipeNpcId = -1;
    public string SnipeNpcName = "ký gửi;kí gửi;king furry;santa";
    public string SnipeMenuKeyword = "ký gửi;kí gửi;mua bán";
    public int SnipeMenuIndex = -1;
    public string SnipeScanMode = "fast_packet"; // fast_packet | reopen_npc
    public List<int> SnipeTabs = new() { 0, 1, 2, 3 };
    public string SnipePageMode = "first";       // first | last | both
    public int SnipeScanDelayMs = 120;
    public int SnipePostBuySec = 10;
    public bool SnipeSkipOwnItem = true;
    public string SnipeMultiMode = "stagger";    // stagger | split_tabs | independent
    public string SnipeAntiAfkMode = "nudge";    // nudge | jump | off
    public bool SnipeAutoSkill;
    public string SnipeSkillMode = "ids";        // ids | all
    public string SnipeSkillIds = "24;0";
    public List<SnipeRuleData> SnipeRules = new();

    public string ZoneStrategy = "stay";
    public int FixedZoneId;
    public int AutoBeanHp = 25;
    public int AutoBeanMp = 20;
    public bool AutoAskClanBean;

    public float GameSpeed = 1.0f;
    public int CharSpeed = 9;
    public int TargetFps = 20;
    public bool BlackScreenVps;
    public bool ShowMobGraphics;
    public bool ShowCharGraphics = true;
    public bool HorizontalInventory = true;
    public bool HeadlessMode;

    public static KyGuiProfile LoadFromFile(string path)
    {
        if (string.IsNullOrWhiteSpace(path) || !File.Exists(path)) return new KyGuiProfile();
        try
        {
            using var doc = JsonDocument.Parse(File.ReadAllText(path));
            return FromJson(doc.RootElement);
        }
        catch
        {
            return new KyGuiProfile();
        }
    }

    public static KyGuiProfile FromJson(JsonElement root)
    {
        var p = new KyGuiProfile();
        if (root.ValueKind != JsonValueKind.Object) return p;

        p.Id = GetStr(root, "id", p.Id);
        p.Name = GetStr(root, "name", p.Name);

        p.SnipeEnabled = GetBool(root, "snipe_enabled", p.SnipeEnabled);
        p.SnipeMapId = GetInt(root, "snipe_map_id", p.SnipeMapId);
        p.SnipeNpcId = GetInt(root, "snipe_npc_id", p.SnipeNpcId);
        p.SnipeNpcName = GetStr(root, "snipe_npc_name", p.SnipeNpcName);
        p.SnipeMenuKeyword = GetStr(root, "snipe_menu_keyword", p.SnipeMenuKeyword);
        p.SnipeMenuIndex = GetInt(root, "snipe_menu_index", p.SnipeMenuIndex);
        p.SnipeScanMode = GetStr(root, "snipe_scan_mode", p.SnipeScanMode);
        var tabs = GetIntList(root, "snipe_tabs");
        if (tabs.Count > 0) p.SnipeTabs = tabs;
        p.SnipePageMode = GetStr(root, "snipe_page_mode", p.SnipePageMode);
        p.SnipeScanDelayMs = System.Math.Max(50, GetInt(root, "snipe_scan_delay_ms", p.SnipeScanDelayMs));
        p.SnipePostBuySec = System.Math.Max(0, GetInt(root, "snipe_post_buy_sec", p.SnipePostBuySec));
        p.SnipeSkipOwnItem = GetBool(root, "snipe_skip_own_item", p.SnipeSkipOwnItem);
        p.SnipeMultiMode = GetStr(root, "snipe_multi_mode", p.SnipeMultiMode);
        p.SnipeAntiAfkMode = GetStr(root, "snipe_anti_afk_mode", p.SnipeAntiAfkMode);
        p.SnipeAutoSkill = GetBool(root, "snipe_auto_skill", p.SnipeAutoSkill);
        p.SnipeSkillMode = GetStr(root, "snipe_skill_mode", p.SnipeSkillMode);
        p.SnipeSkillIds = GetStr(root, "snipe_skill_ids", p.SnipeSkillIds);
        p.SnipeRules = GetSnipeRules(root, "snipe_rules");

        p.ZoneStrategy = GetStr(root, "zone_strategy", p.ZoneStrategy);
        p.FixedZoneId = GetInt(root, "fixed_zone_id", p.FixedZoneId);
        p.AutoBeanHp = GetInt(root, "auto_bean_hp", p.AutoBeanHp);
        p.AutoBeanMp = GetInt(root, "auto_bean_mp", p.AutoBeanMp);
        p.AutoAskClanBean = GetBool(root, "auto_ask_clan_bean", p.AutoAskClanBean);

        p.GameSpeed = GetFloat(root, "game_speed", p.GameSpeed);
        p.CharSpeed = GetInt(root, "char_speed", p.CharSpeed);
        p.TargetFps = GetInt(root, "target_fps", p.TargetFps);
        p.BlackScreenVps = GetBool(root, "black_screen_vps", p.BlackScreenVps);
        p.ShowMobGraphics = GetBool(root, "show_mob_graphics", p.ShowMobGraphics);
        p.ShowCharGraphics = GetBool(root, "show_char_graphics", p.ShowCharGraphics);
        p.HorizontalInventory = GetBool(root, "horizontal_inventory", p.HorizontalInventory);
        p.HeadlessMode = GetBool(root, "headless_mode", p.HeadlessMode);
        return p;
    }

    private static List<SnipeRuleData> GetSnipeRules(JsonElement root, string key)
    {
        var list = new List<SnipeRuleData>();
        if (!root.TryGetProperty(key, out var arr) || arr.ValueKind != JsonValueKind.Array) return list;
        foreach (var el in arr.EnumerateArray())
        {
            if (el.ValueKind != JsonValueKind.Object) continue;
            list.Add(new SnipeRuleData
            {
                Id = GetStr(el, "id", ""),
                Enabled = GetBool(el, "enabled", true),
                Name = GetStr(el, "name", ""),
                ItemIds = GetStr(el, "item_ids", ""),
                Currency = GetStr(el, "currency", "gold"),
                PriceMode = GetStr(el, "price_mode", "unit"),
                MaxPrice = GetLong(el, "max_price", 0),
                MinQty = GetInt(el, "min_qty", 1),
                MaxQty = GetInt(el, "max_qty", 0),
                Options = GetStr(el, "options", "")
            });
        }
        return list;
    }

    private static string GetStr(JsonElement el, string key, string def)
    {
        if (!el.TryGetProperty(key, out var v)) return def;
        return v.ValueKind == JsonValueKind.String ? (v.GetString() ?? def)
            : (v.ValueKind == JsonValueKind.Null ? def : v.ToString());
    }

    private static int GetInt(JsonElement el, string key, int def)
    {
        if (!el.TryGetProperty(key, out var v)) return def;
        if (v.ValueKind == JsonValueKind.Number && v.TryGetInt32(out int n)) return n;
        return int.TryParse(v.ToString(), out int p) ? p : def;
    }

    private static long GetLong(JsonElement el, string key, long def)
    {
        if (!el.TryGetProperty(key, out var v)) return def;
        if (v.ValueKind == JsonValueKind.Number && v.TryGetInt64(out long n)) return n;
        return long.TryParse(v.ToString(), out long p) ? p : def;
    }

    private static float GetFloat(JsonElement el, string key, float def)
    {
        if (!el.TryGetProperty(key, out var v)) return def;
        if (v.ValueKind == JsonValueKind.Number && v.TryGetSingle(out float n)) return n;
        return float.TryParse(v.ToString(), NumberStyles.Any, CultureInfo.InvariantCulture, out float p) ? p : def;
    }

    private static bool GetBool(JsonElement el, string key, bool def)
    {
        if (!el.TryGetProperty(key, out var v)) return def;
        if (v.ValueKind == JsonValueKind.True) return true;
        if (v.ValueKind == JsonValueKind.False) return false;
        return bool.TryParse(v.ToString(), out bool p) ? p : def;
    }

    private static List<int> GetIntList(JsonElement el, string key)
    {
        var list = new List<int>();
        if (!el.TryGetProperty(key, out var arr) || arr.ValueKind != JsonValueKind.Array) return list;
        foreach (var item in arr.EnumerateArray())
        {
            if (item.ValueKind == JsonValueKind.Number && item.TryGetInt32(out int n)) list.Add(n);
            else if (int.TryParse(item.ToString(), out int p)) list.Add(p);
        }
        return list;
    }
}
