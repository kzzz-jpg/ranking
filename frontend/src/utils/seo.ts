// Minimal SEO helper for this SPA: keeps <title>, description, Open Graph,
// Twitter card, canonical link and robots meta in sync per route.
// Googlebot renders JS, so updating these at runtime is picked up on crawl.

const SITE_NAME = 'Kzzz Rank'
const DEFAULT_DESCRIPTION =
  '歷年競程比賽記分板封存 — CMS / DOMjudge 排名、成績與隊伍資料的可瀏覽歸檔。'

function upsertMeta(selector: string, attr: 'name' | 'property', key: string, content: string) {
  let el = document.head.querySelector<HTMLMetaElement>(selector)
  if (!el) {
    el = document.createElement('meta')
    el.setAttribute(attr, key)
    document.head.appendChild(el)
  }
  el.setAttribute('content', content)
}

function upsertLink(rel: string, href: string) {
  let el = document.head.querySelector<HTMLLinkElement>(`link[rel="${rel}"]`)
  if (!el) {
    el = document.createElement('link')
    el.setAttribute('rel', rel)
    document.head.appendChild(el)
  }
  el.setAttribute('href', href)
}

export interface SeoOptions {
  title?: string // page title; full title becomes `${title} · ${SITE_NAME}`
  description?: string
  type?: 'website' | 'article' // og:type
  noindex?: boolean
}

export function setSeo(opts: SeoOptions = {}) {
  const title = opts.title
    ? `${opts.title} · ${SITE_NAME}`
    : `${SITE_NAME} — 歷年競程比賽記分板`
  const description = opts.description || DEFAULT_DESCRIPTION
  const url = window.location.href.split('#')[0]

  document.title = title

  upsertMeta('meta[name="description"]', 'name', 'description', description)
  upsertMeta('meta[name="robots"]', 'name', 'robots', opts.noindex ? 'noindex, nofollow' : 'index, follow')

  upsertMeta('meta[property="og:title"]', 'property', 'og:title', title)
  upsertMeta('meta[property="og:description"]', 'property', 'og:description', description)
  upsertMeta('meta[property="og:type"]', 'property', 'og:type', opts.type || 'website')
  upsertMeta('meta[property="og:url"]', 'property', 'og:url', url)
  upsertMeta('meta[property="og:site_name"]', 'property', 'og:site_name', SITE_NAME)
  upsertMeta('meta[property="og:locale"]', 'property', 'og:locale', 'zh_TW')

  upsertMeta('meta[name="twitter:card"]', 'name', 'twitter:card', 'summary')
  upsertMeta('meta[name="twitter:title"]', 'name', 'twitter:title', title)
  upsertMeta('meta[name="twitter:description"]', 'name', 'twitter:description', description)

  upsertLink('canonical', url)
}

export function setNoIndex() {
  setSeo({ noindex: true })
}