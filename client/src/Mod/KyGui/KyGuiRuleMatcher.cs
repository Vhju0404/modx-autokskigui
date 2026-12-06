using System;
using System.Collections.Generic;
using System.Text;

namespace Mod.KyGui;

public struct OptionCond
{
    public int Id;
    public int MinParam;
}

public sealed class CompiledSnipeRule
{
    public string Id = "";
    public string Name = "";
    public bool Enabled;
    public int[] ItemIds = Array.Empty<int>();
    public int CurrencyMode; // 0=gold, 1=gem, 2=any
    public bool IsUnitPrice;
    public long MaxPrice;
    public int MinQty;
    public int MaxQty;
    public OptionCond[] Options = Array.Empty<OptionCond>();
}

public struct SnipeMatchHit
{
    public bool Matched;
    public CompiledSnipeRule Rule;
    public int TemplateId;
    public int ItemId;
    public string ItemName;
    public int Quantity;
    public sbyte MoneyType; // 0=gold, 1=gem
    public string Currency; // "gold" | "gem"
    public int TotalPrice;
    public long UnitPrice;
    public string OptionsText;
}

public readonly struct RawShopItem
{
    public readonly int TemplateId;
    public readonly int ItemId;
    public readonly string ItemName;
    public readonly int BuyCoin;
    public readonly int BuyGold;
    public readonly int Quantity;
    public readonly sbyte IsMe;
    public readonly (int Id, int Param, string Text)[] Options;

    public RawShopItem(int templateId, int itemId, string itemName, int buyCoin, int buyGold, int quantity, sbyte isMe, (int Id, int Param, string Text)[] options)
    {
        TemplateId = templateId;
        ItemId = itemId;
        ItemName = itemName;
        BuyCoin = buyCoin;
        BuyGold = buyGold;
        Quantity = quantity;
        IsMe = isMe;
        Options = options;
    }
}

public static class KyGuiRuleMatcher
{
    private static readonly char[] IdSeps = { ';', ',', ' ', '\t', '\r', '\n' };
    private static readonly char[] OptSeps = { ';', ',' };
    private static readonly char[] OptValSeps = { ':', '=' };

    public static int[] ParseIntList(string raw)
    {
        if (string.IsNullOrEmpty(raw)) return Array.Empty<int>();
        string[] parts = raw.Split(IdSeps, StringSplitOptions.RemoveEmptyEntries);
        var list = new List<int>(parts.Length);
        for (int i = 0; i < parts.Length; i++)
        {
            if (int.TryParse(parts[i].Trim(), out int v) && v >= 0 && !list.Contains(v))
                list.Add(v);
        }
        return list.ToArray();
    }

    public static OptionCond[] ParseOptionConds(string raw)
    {
        if (string.IsNullOrEmpty(raw)) return Array.Empty<OptionCond>();
        string[] parts = raw.Split(OptSeps, StringSplitOptions.RemoveEmptyEntries);
        var list = new List<OptionCond>(parts.Length);
        for (int i = 0; i < parts.Length; i++)
        {
            string p = parts[i].Trim();
            if (p.Length == 0) continue;
            int sep = p.IndexOfAny(OptValSeps);
            if (sep >= 0)
            {
                if (int.TryParse(p.Substring(0, sep).Trim(), out int id) && id >= 0)
                {
                    if (!int.TryParse(p.Substring(sep + 1).Trim(), out int minVal) || minVal < 0) minVal = 0;
                    list.Add(new OptionCond { Id = id, MinParam = minVal });
                }
            }
            else if (int.TryParse(p, out int id) && id >= 0)
            {
                list.Add(new OptionCond { Id = id, MinParam = 0 });
            }
        }
        return list.ToArray();
    }

    public static CompiledSnipeRule[] CompileRules(List<SnipeRuleData> rawRules)
    {
        if (rawRules == null || rawRules.Count == 0) return Array.Empty<CompiledSnipeRule>();
        var list = new List<CompiledSnipeRule>(rawRules.Count);
        for (int i = 0; i < rawRules.Count; i++)
        {
            var r = rawRules[i];
            if (r == null || !r.Enabled || r.MaxPrice <= 0) continue;
            string cur = (r.Currency ?? "gold").Trim().ToLowerInvariant();
            int curMode = cur == "gem" ? 1 : (cur == "any" ? 2 : 0);
            string pm = (r.PriceMode ?? "unit").Trim().ToLowerInvariant();
            list.Add(new CompiledSnipeRule
            {
                Id = r.Id ?? "",
                Name = string.IsNullOrEmpty(r.Name) ? ("Rule #" + (i + 1)) : r.Name,
                Enabled = true,
                ItemIds = ParseIntList(r.ItemIds),
                CurrencyMode = curMode,
                IsUnitPrice = pm != "total",
                MaxPrice = r.MaxPrice,
                MinQty = r.MinQty > 0 ? r.MinQty : 1,
                MaxQty = r.MaxQty > 0 ? r.MaxQty : 0,
                Options = ParseOptionConds(r.Options)
            });
        }
        return list.ToArray();
    }

    public static bool HasAnyAffordableRule(CompiledSnipeRule[] rules, long myGold, int myGem)
    {
        if (rules == null || rules.Length == 0) return false;
        for (int i = 0; i < rules.Length; i++)
        {
            var r = rules[i];
            if (!r.Enabled) continue;
            if (r.CurrencyMode == 0 && myGold > 0) return true;
            if (r.CurrencyMode == 1 && myGem > 0) return true;
            if (r.CurrencyMode == 2 && (myGold > 0 || myGem > 0)) return true;
        }
        return false;
    }

    public static bool TryMatchItem(Item item, CompiledSnipeRule[] rules, bool skipOwn, long myGold, int myGem, int bagFree, out SnipeMatchHit hit)
    {
        hit = default;
        if (item == null || item.template == null || bagFree <= 0) return false;
        var opts = ExtractOptions(item);
        string name = !string.IsNullOrEmpty(item.template.name) ? item.template.name : ("Item #" + item.template.id);
        var raw = new RawShopItem(item.template.id, item.itemId, name, item.buyCoin, item.buyGold, item.quantity, item.isMe, opts);
        return TryMatchRaw(raw, rules, skipOwn, myGold, myGem, bagFree, out hit);
    }

    public static bool TryMatchRaw(RawShopItem item, CompiledSnipeRule[] rules, bool skipOwn, long myGold, int myGem, int bagFree, out SnipeMatchHit hit)
    {
        hit = default;
        if (bagFree <= 0 || rules == null || rules.Length == 0) return false;
        if (skipOwn && item.IsMe != 0) return false;

        int tplId = item.TemplateId;
        int qty = item.Quantity > 0 ? item.Quantity : 1;

        for (int i = 0; i < rules.Length; i++)
        {
            var r = rules[i];
            if (!r.Enabled || r.MaxPrice <= 0) continue;

            if (r.ItemIds.Length > 0)
            {
                bool idOk = false;
                for (int k = 0; k < r.ItemIds.Length; k++)
                {
                    if (r.ItemIds[k] == tplId) { idOk = true; break; }
                }
                if (!idOk) continue;
            }

            if (qty < r.MinQty) continue;
            if (r.MaxQty > 0 && qty > r.MaxQty) continue;

            sbyte chosenType = -1;
            string chosenCur = "";
            int chosenTotal = 0;

            if ((r.CurrencyMode == 0 || r.CurrencyMode == 2) && item.BuyCoin > 0 && myGold >= item.BuyCoin)
            {
                long cmp = r.IsUnitPrice ? (item.BuyCoin / qty) : item.BuyCoin;
                if (cmp <= r.MaxPrice)
                {
                    chosenType = 0;
                    chosenCur = "gold";
                    chosenTotal = item.BuyCoin;
                }
            }
            if (chosenType < 0 && (r.CurrencyMode == 1 || r.CurrencyMode == 2) && item.BuyGold > 0 && myGem >= item.BuyGold)
            {
                long cmp = r.IsUnitPrice ? (item.BuyGold / qty) : item.BuyGold;
                if (cmp <= r.MaxPrice)
                {
                    chosenType = 1;
                    chosenCur = "gem";
                    chosenTotal = item.BuyGold;
                }
            }
            if (chosenType < 0) continue;

            if (r.Options.Length > 0 && !CheckOptions(item.Options, r.Options)) continue;

            hit = new SnipeMatchHit
            {
                Matched = true,
                Rule = r,
                TemplateId = tplId,
                ItemId = item.ItemId,
                ItemName = string.IsNullOrEmpty(item.ItemName) ? ("Item #" + tplId) : item.ItemName,
                Quantity = qty,
                MoneyType = chosenType,
                Currency = chosenCur,
                TotalPrice = chosenTotal,
                UnitPrice = chosenTotal / qty,
                OptionsText = FormatOptionsBrief(item.Options)
            };
            return true;
        }
        return false;
    }

    private static (int Id, int Param, string Text)[] ExtractOptions(Item item)
    {
        if (item.itemOption == null || item.itemOption.Length == 0)
            return Array.Empty<(int, int, string)>();
        var list = new List<(int, int, string)>(item.itemOption.Length);
        for (int i = 0; i < item.itemOption.Length; i++)
        {
            var op = item.itemOption[i];
            if (op == null || op.optionTemplate == null) continue;
            string s = op.getOptionString() ?? "";
            list.Add((op.optionTemplate.id, op.param, s));
        }
        return list.ToArray();
    }

    private static bool CheckOptions((int Id, int Param, string Text)[] opts, OptionCond[] conds)
    {
        if (opts == null || opts.Length == 0) return false;
        for (int c = 0; c < conds.Length; c++)
        {
            int needId = conds[c].Id;
            int needMin = conds[c].MinParam;
            bool ok = false;
            for (int j = 0; j < opts.Length; j++)
            {
                if (opts[j].Id == needId && opts[j].Param >= needMin)
                {
                    ok = true;
                    break;
                }
            }
            if (!ok) return false;
        }
        return true;
    }

    private static string FormatOptionsBrief((int Id, int Param, string Text)[] opts)
    {
        if (opts == null || opts.Length == 0) return "";
        var sb = new StringBuilder(64);
        int added = 0;
        for (int i = 0; i < opts.Length && added < 4; i++)
        {
            int id = opts[i].Id;
            if (id == 73 || id == 30) continue;
            if (added > 0) sb.Append(", ");
            if (!string.IsNullOrEmpty(opts[i].Text)) sb.Append(opts[i].Text);
            else sb.Append('#').Append(id).Append(':').Append(opts[i].Param);
            added++;
        }
        return sb.ToString();
    }

    public static string NormalizeVN(string input)
    {
        if (string.IsNullOrEmpty(input)) return "";
        string s = input.ToLowerInvariant();
        var sb = new StringBuilder(s.Length);
        for (int i = 0; i < s.Length; i++)
        {
            char ch = s[i];
            switch (ch)
            {
                case 'á': case 'à': case 'ả': case 'ã': case 'ạ':
                case 'ă': case 'ắ': case 'ằ': case 'ẳ': case 'ẵ': case 'ặ':
                case 'â': case 'ấ': case 'ầ': case 'ẩ': case 'ẫ': case 'ậ':
                    sb.Append('a'); break;
                case 'é': case 'è': case 'ẻ': case 'ẽ': case 'ẹ':
                case 'ê': case 'ế': case 'ề': case 'ể': case 'ễ': case 'ệ':
                    sb.Append('e'); break;
                case 'í': case 'ì': case 'ỉ': case 'ĩ': case 'ị':
                    sb.Append('i'); break;
                case 'ó': case 'ò': case 'ỏ': case 'õ': case 'ọ':
                case 'ô': case 'ố': case 'ồ': case 'ổ': case 'ỗ': case 'ộ':
                case 'ơ': case 'ớ': case 'ờ': case 'ở': case 'ỡ': case 'ợ':
                    sb.Append('o'); break;
                case 'ú': case 'ù': case 'ủ': case 'ũ': case 'ụ':
                case 'ư': case 'ứ': case 'ừ': case 'ử': case 'ữ': case 'ự':
                    sb.Append('u'); break;
                case 'ý': case 'ỳ': case 'ỷ': case 'ỹ': case 'ỵ':
                    sb.Append('y'); break;
                case 'đ':
                    sb.Append('d'); break;
                default:
                    sb.Append(ch); break;
            }
        }
        return sb.ToString();
    }
}
