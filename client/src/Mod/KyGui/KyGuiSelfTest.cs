using System;
using System.Collections.Generic;
using System.Text.Json;

namespace Mod.KyGui;

public static class KyGuiSelfTest
{
    public static void Run(Action<string, bool> check)
    {
        check("KyGui.NormalizeVN",
            KyGuiRuleMatcher.NormalizeVN("Cửa Hàng Ký Gửi — Đậu 7") == "cua hang ky gui — dau 7");

        string sig = KyGuiBridge.ComputeClientSig("acc_1");
        check("KyGui.SignatureFnv64", sig.Length == 16 && sig == KyGuiBridge.ComputeClientSig("acc_1"));

        var rules = KyGuiRuleMatcher.CompileRules(new List<SnipeRuleData>
        {
            new()
            {
                Id = "r1", Enabled = true, Name = "Giay 3 sao",
                ItemIds = "750;65", Currency = "gold", PriceMode = "unit",
                MaxPrice = 500_000, MinQty = 1, MaxQty = 10, Options = "107:3"
            }
        });
        var cheap = new RawShopItem(750, 999, "Giay", 1_000_000, 0, 2, 0, new[] { (107, 4, "4 sao") });
        var own = new RawShopItem(750, 998, "Giay", 500_000, 0, 1, 1, new[] { (107, 4, "4 sao") });
        var lowStar = new RawShopItem(750, 997, "Giay", 500_000, 0, 1, 0, new[] { (107, 2, "2 sao") });

        bool ok1 = KyGuiRuleMatcher.TryMatchRaw(cheap, rules, true, 5_000_000, 0, 5, out var hit)
                   && hit.ItemId == 999 && hit.MoneyType == 0 && hit.UnitPrice == 500_000;
        bool ok2 = !KyGuiRuleMatcher.TryMatchRaw(own, rules, true, 5_000_000, 0, 5, out _);
        bool ok3 = !KyGuiRuleMatcher.TryMatchRaw(lowStar, rules, true, 5_000_000, 0, 5, out _);
        check("KyGui.RuleMatchUnitPriceAndOptions", ok1 && ok2 && ok3);

        const string js = """{"snipe_map_id":84,"snipe_scan_delay_ms":80,"snipe_tabs":[0,2],"snipe_rules":[{"id":"a","enabled":true,"item_ids":"750","currency":"gem","price_mode":"total","max_price":50}]}""";
        using (var doc = JsonDocument.Parse(js))
        {
            var p = KyGuiProfile.FromJson(doc.RootElement);
            check("KyGui.ProfileJsonParse", p.SnipeMapId == 84 && p.SnipeScanDelayMs == 80 && p.SnipeTabs.Count == 2 && p.SnipeRules.Count == 1);
        }

        long s0 = KyGuiPlugin.ComputeNextScanTime(10000, 200, 100, 2);
        check("KyGui.StaggerEpochAlignment", s0 >= 10035 && (s0 % 200) == 100);
    }
}
