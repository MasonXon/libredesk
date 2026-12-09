export const REPO = 'https://github.com/MasonXon/libredesk'

export function buildLegalLinks(version) {
  const ref = /^v\d/.test(version) ? version : 'main'
  return [
    {
      key: 'source',
      labelKey: 'legal.source',
      label: 'Source code',
      href: REPO + '/tree/' + ref
    },
    {
      key: 'license',
      labelKey: 'legal.license',
      label: 'AGPL-3.0 License',
      href: REPO + '/blob/' + ref + '/LICENSE'
    },
    {
      key: 'notice',
      labelKey: 'legal.notice',
      label: 'Legal notice',
      href: REPO + '/blob/' + ref + '/NOTICE'
    }
  ]
}

export const LEGAL_LINKS = buildLegalLinks(import.meta.env.VITE_APP_VERSION)
