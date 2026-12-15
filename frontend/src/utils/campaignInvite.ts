// The auth cookie follows email verification and same-site OAuth callbacks.
// It never substitutes for a required signup code or an affiliate referral.
export function setCampaignInvite(value?: unknown) {
  const code = typeof value === 'string' && /^AC-[A-Z2-7]{10}$/.test(value) ? value : ''
  if (typeof document !== 'undefined') {
    const secure = window.location.protocol === 'https:' ? '; Secure' : ''
    document.cookie = `campaign_invite=${code}; Path=/api/v1/auth; Max-Age=${code ? 1800 : 0}; SameSite=Lax${secure}`
  }
  return Boolean(code)
}
