import type { CustomerCacheCostDetail, CustomerCacheCostKind, CustomerCostDetails, UsageLog } from '@/types'

export type CostComponent = 'input_cost' | 'output_cost' | 'image_input_cost' | 'image_output_cost' | 'cache_creation_cost' | 'cache_read_cost'
const components: CostComponent[] = ['input_cost', 'output_cost', 'image_input_cost', 'image_output_cost', 'cache_creation_cost', 'cache_read_cost']
// Billing commands are canonicalized to eight decimal places; raw display
// quotes retain their precision. This tolerance is only for the final money.
const closeMoney = (a: number, b: number) => Math.abs(a - b) <= 5.00001e-9 + Math.abs(b) * 1e-12
const close = (a: number, b: number) => Math.abs(a - b) <= 1e-10 + Math.abs(b) * 1e-12

// Only compare the settled amounts here. Validating all token components is
// reserved for the open popover, not every row of a usage page.
export function modelCardDiscount(row: UsageLog) {
  const card = row.model_card_discount
  if (!card) return null
  if (!Number.isInteger(card.pay_percent) || card.pay_percent < 1 || card.pay_percent > 99 ||
      !Number.isFinite(card.saved) || card.saved <= 0 || !Number.isFinite(row.actual_cost) || row.actual_cost <= 0) return null

  const original = row.actual_cost + card.saved
  // The ledger truncates the saving to eight decimals. A smaller saving
  // means only part of the charge received the advertised discount.
  const expected = Math.floor(Math.round(original * 1e8) * (100 - card.pay_percent) / 100) / 1e8
  if (card.saved > expected + 1e-10) return null
  return { ...card, original, partial: !close(card.saved, expected) }
}

export function customerCardQuote(row: UsageLog | null) {
  const card = row && modelCardDiscount(row)
  if (!row || !card) return null

  // Validate Free Fast against the charge *before* applying the card.
  // A regular token quote is already present in the cost columns.
  const { original } = card
  const base = row.customer_cost_details
    ? originalSnapshot({ ...row, actual_cost: original })
    : regularCardQuote(row, original)
  if (!base || base.probe_penalty || base.multiplier <= 0) return null

  const factor = card.partial ? row.actual_cost / original : card.pay_percent / 100
  const detail = { ...base, total_cost: base.total_cost * factor, actual_cost: row.actual_cost }
  for (const key of components) detail[key] *= factor
  detail.cache_cost_details = base.cache_cost_details?.map(line => ({ ...line, unit_price: line.unit_price * factor }))
  return { base, detail }
}

export function customerCostSnapshot(row: UsageLog | null): CustomerCostDetails | null {
  return row?.model_card_discount ? customerCardQuote(row)?.detail ?? null : originalSnapshot(row)
}

function regularCardQuote(row: UsageLog, original: number): CustomerCostDetails | null {
  if (row.billing_mode && row.billing_mode !== 'token') return null
  const sum = components.reduce((total, key) => total + (row[key] ?? 0), 0)
  if (Math.abs(sum - row.total_cost) > 5e-10 || !closeMoney(row.total_cost * row.rate_multiplier, original)) return null
  return {
    version: 1, free_fast: false, multiplier: row.rate_multiplier, actual_cost: original,
    total_cost: row.total_cost, input_cost: row.input_cost, output_cost: row.output_cost,
    cache_creation_cost: row.cache_creation_cost, cache_read_cost: row.cache_read_cost,
    image_input_cost: row.image_input_cost ?? 0, image_output_cost: row.image_output_cost ?? 0,
  }
}

function originalSnapshot(row: UsageLog | null): CustomerCostDetails | null {
  const detail = row?.customer_cost_details
  if (row && detail?.version === 4 && detail.probe_penalty) {
    const penalty = detail.probe_penalty
    if (![...components.map(key => detail[key]), detail.total_cost, detail.actual_cost, detail.multiplier, penalty.minimum_charge, penalty.adjustment].every(value => Number.isFinite(value) && value >= 0)) return null
    if (!closeMoney(detail.actual_cost, row.actual_cost) || !closeMoney(penalty.actual_cost, row.actual_cost) ||
        !closeMoney(detail.total_cost * detail.multiplier + penalty.adjustment, detail.actual_cost) ||
        !closeMoney(penalty.minimum_charge, detail.actual_cost)) return null
    return detail
  }
  if (!row || !['priority', 'fast', 'ultrafast'].includes(row.service_tier ?? '') || !detail || ![1, 2].includes(detail.version) || (row.service_tier === 'ultrafast' ? detail.free_ultrafast !== true : detail.free_fast !== true)) return null
  if (![...components.map(key => detail[key]), detail.total_cost, detail.actual_cost, detail.multiplier].every(value => Number.isFinite(value) && value >= 0)) return null
  const sum = components.reduce((total, key) => total + detail[key], 0)
  if (!close(sum, detail.total_cost) || !close(sum * detail.multiplier, detail.actual_cost) || !closeMoney(detail.actual_cost, row.actual_cost)) return null
  if (detail.version === 2 && !validCachePrices(row, detail)) return null
  return detail
}

// No current group settings or catalogue prices. A complete token-only
// Priority breakdown with a different charge has no recoverable customer quote.
// Mixed modalities, per-request prices and additive fees can legitimately use
// different rates: retain their recorded display when no snapshot exists.
export function customerCostsUnknown(row: UsageLog | null, detail = customerCostSnapshot(row)): boolean {
  if (row?.model_card_discount) return !detail
  if (!row || !['priority', 'fast', 'ultrafast'].includes(row.service_tier ?? '') || detail) return false
  if (row.customer_cost_details) return true
  if (row.billing_mode && row.billing_mode !== 'token') return false
  if ([row.image_count, row.image_input_tokens, row.image_output_tokens, row.image_input_cost, row.image_output_cost].some(value => (value ?? 0) > 0)) return false
  const sum = components.reduce((total, key) => total + (row[key] ?? 0), 0)
  // Stored component columns have ten decimal places; account for their
  // independent rounding without treating an additive tool fee as token cost.
  if (Math.abs(sum - row.total_cost) > 5e-10 + Math.abs(row.total_cost) * 1e-12) return false
  return !closeMoney(row.total_cost * row.rate_multiplier, row.actual_cost)
}

const cacheKinds: CustomerCacheCostKind[] = ['read', 'read_image', 'write', 'write_5m', 'write_1h', 'write_30m', 'write_12h']
function validCachePrices(row: UsageLog, detail: CustomerCostDetails): boolean {
  const lines = detail.cache_cost_details ?? []
  if (!Array.isArray(lines)) return false
  const seen = new Set<string>()
  let writeTokens = 0, readTokens = 0, writeCost = 0, readCost = 0
  for (const line of lines) {
    if (!line || !cacheKinds.includes(line.kind) || seen.has(line.kind) || !Number.isInteger(line.tokens) || line.tokens <= 0 || !Number.isFinite(line.unit_price) || line.unit_price < 0) return false
    seen.add(line.kind)
    if (line.kind.startsWith('write')) { writeTokens += line.tokens; writeCost += line.tokens * line.unit_price }
    else { readTokens += line.tokens; readCost += line.tokens * line.unit_price }
  }
  return writeTokens === (row.cache_creation_tokens ?? 0) && readTokens === (row.cache_read_tokens ?? 0) && close(writeCost, detail.cache_creation_cost) && close(readCost, detail.cache_read_cost)
}

export function customerCachePrices(row: UsageLog | null, detail = customerCostSnapshot(row)): Array<Omit<CustomerCacheCostDetail, 'unit_price'> & { unit_price: number | null }> {
  if (!row || (!detail && !customerCostsUnknown(row, detail))) return []
  if (detail?.version === 2) return detail.cache_cost_details ?? []
  // Version 1 saved aggregates only. TTL counts can label unknown prices, but
  // cannot reconstruct a price. Do not consult today's catalogue or group.
  const lines: Array<Omit<CustomerCacheCostDetail, 'unit_price'> & { unit_price: number | null }> = []
  const add = (kind: CustomerCacheCostKind, tokens: number | undefined) => { if ((tokens ?? 0) > 0) lines.push({ kind, tokens: tokens!, unit_price: null }) }
  if ((row.cache_creation_30m_tokens ?? 0) + (row.cache_creation_12h_tokens ?? 0) === row.cache_creation_tokens) {
    add('write_30m', row.cache_creation_30m_tokens); add('write_12h', row.cache_creation_12h_tokens)
  } else if ((row.cache_creation_5m_tokens ?? 0) + (row.cache_creation_1h_tokens ?? 0) === row.cache_creation_tokens) {
    add('write_5m', row.cache_creation_5m_tokens); add('write_1h', row.cache_creation_1h_tokens)
  } else { add('write', row.cache_creation_tokens) }
  add('read', row.cache_read_tokens)
  if (detail && row.model_card_discount) {
    // Only a single homogeneous price can be recovered from a subtotal.
    const writes = lines.filter(line => line.kind.startsWith('write'))
    if (writes.length === 1) writes[0].unit_price = detail.cache_creation_cost / writes[0].tokens
    const read = lines.find(line => line.kind === 'read')
    if (read && !row.image_input_tokens) read.unit_price = detail.cache_read_cost / read.tokens
  }
  return lines
}
