use crate::bot::profile::SnipeRule;
use crate::state::KyGuiItem;
use crate::world::shared::SharedWorld;

#[derive(Clone, Debug)]
pub struct OptionCond {
    pub id: i16,
    pub min_param: i32,
}

#[derive(Clone, Debug)]
pub struct CompiledRule {
    pub name: String,
    pub enabled: bool,
    pub item_ids: Vec<i16>,
    pub currency_mode: u8, // 0=gold, 1=gem, 2=any
    pub is_unit_price: bool,
    pub max_price: i64,
    pub min_qty: i32,
    pub max_qty: i32,
    pub options: Vec<OptionCond>,
}

#[derive(Clone, Debug)]
pub struct SnipeHit {
    pub rule_name: String,
    pub template_id: i16,
    pub item_id: i16,
    pub item_name: String,
    pub quantity: i32,
    pub money_type: i8, // 0=gold, 1=gem
    pub currency: &'static str,
    pub total_price: i32,
    pub unit_price: i64,
    pub options_text: String,
}

pub fn parse_int_list(raw: &str) -> Vec<i16> {
    let mut out = Vec::new();
    for tok in raw.split(|c: char| matches!(c, ';' | ',' | ' ' | '\t' | '\r' | '\n')) {
        let t = tok.trim();
        if let Ok(v) = t.parse::<i16>() {
            if v >= 0 && !out.contains(&v) {
                out.push(v);
            }
        }
    }
    out
}

pub fn parse_option_conds(raw: &str) -> Vec<OptionCond> {
    let mut out = Vec::new();
    for tok in raw.split(|c: char| c == ';' || c == ',') {
        let t = tok.trim();
        if t.is_empty() {
            continue;
        }
        if let Some(pos) = t.find(|c: char| c == ':' || c == '=') {
            if let Ok(id) = t[..pos].trim().parse::<i16>() {
                if id >= 0 {
                    let min_p = t[pos + 1..].trim().parse::<i32>().unwrap_or(0).max(0);
                    out.push(OptionCond { id, min_param: min_p });
                }
            }
        } else if let Ok(id) = t.parse::<i16>() {
            if id >= 0 {
                out.push(OptionCond { id, min_param: 0 });
            }
        }
    }
    out
}

pub fn compile_rules(raw: &[SnipeRule]) -> Vec<CompiledRule> {
    let mut out = Vec::with_capacity(raw.len());
    for (i, r) in raw.iter().enumerate() {
        if !r.enabled || r.max_price <= 0 {
            continue;
        }
        let cur = r.currency.trim().to_ascii_lowercase();
        let currency_mode = if cur == "gem" { 1 } else if cur == "any" { 2 } else { 0 };
        let is_unit_price = r.price_mode.trim().to_ascii_lowercase() != "total";
        let name = if r.name.is_empty() { format!("Rule #{}", i + 1) } else { r.name.clone() };
        out.push(CompiledRule {
            name,
            enabled: true,
            item_ids: parse_int_list(&r.item_ids),
            currency_mode,
            is_unit_price,
            max_price: r.max_price,
            min_qty: r.min_qty.max(1),
            max_qty: r.max_qty.max(0),
            options: parse_option_conds(&r.options),
        });
    }
    out
}

pub fn has_any_affordable_rule(rules: &[CompiledRule], my_gold: i64, my_gem: i32) -> bool {
    rules.iter().any(|r| {
        if !r.enabled {
            return false;
        }
        match r.currency_mode {
            0 => my_gold > 0,
            1 => my_gem > 0,
            _ => my_gold > 0 || my_gem > 0,
        }
    })
}

pub fn try_match_item(
    item: &KyGuiItem,
    rules: &[CompiledRule],
    skip_own: bool,
    my_gold: i64,
    my_gem: i32,
    bag_free: usize,
    world: &SharedWorld,
) -> Option<SnipeHit> {
    if bag_free == 0 || rules.is_empty() {
        return None;
    }
    if skip_own && item.is_me != 0 {
        return None;
    }
    let qty = item.quantity.max(1);
    for r in rules {
        if !r.enabled || r.max_price <= 0 {
            continue;
        }
        if !r.item_ids.is_empty() && !r.item_ids.contains(&item.template_id) {
            continue;
        }
        if qty < r.min_qty || (r.max_qty > 0 && qty > r.max_qty) {
            continue;
        }

        let mut chosen: Option<(i8, &'static str, i32)> = None;
        if (r.currency_mode == 0 || r.currency_mode == 2) && item.buy_coin > 0 && my_gold >= item.buy_coin as i64 {
            let cmp = if r.is_unit_price { (item.buy_coin / qty) as i64 } else { item.buy_coin as i64 };
            if cmp <= r.max_price {
                chosen = Some((0, "gold", item.buy_coin));
            }
        }
        if chosen.is_none()
            && (r.currency_mode == 1 || r.currency_mode == 2)
            && item.buy_gold > 0
            && my_gem >= item.buy_gold
        {
            let cmp = if r.is_unit_price { (item.buy_gold / qty) as i64 } else { item.buy_gold as i64 };
            if cmp <= r.max_price {
                chosen = Some((1, "gem", item.buy_gold));
            }
        }
        let Some((money_type, currency, total_price)) = chosen else {
            continue;
        };

        if !r.options.is_empty() && !check_options(item, &r.options) {
            continue;
        }

        let name = world.item_name(item.template_id);
        let item_name = if name.is_empty() {
            format!("Item #{}", item.template_id)
        } else {
            name
        };
        let options_text = format_options_brief(item);
        return Some(SnipeHit {
            rule_name: r.name.clone(),
            template_id: item.template_id,
            item_id: item.item_id,
            item_name,
            quantity: qty,
            money_type,
            currency,
            total_price,
            unit_price: (total_price / qty) as i64,
            options_text,
        });
    }
    None
}

fn check_options(item: &KyGuiItem, conds: &[OptionCond]) -> bool {
    for c in conds {
        let ok = item.options.iter().any(|o| o.id == c.id && o.param >= c.min_param);
        if !ok {
            return false;
        }
    }
    true
}

fn format_options_brief(item: &KyGuiItem) -> String {
    let mut parts = Vec::new();
    for o in &item.options {
        if o.id == 73 || o.id == 30 {
            continue;
        }
        parts.push(format!("#{}:{}", o.id, o.param));
        if parts.len() >= 4 {
            break;
        }
    }
    parts.join(", ")
}
