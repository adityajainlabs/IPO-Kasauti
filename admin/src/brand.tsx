/** Logo sirf yahin se aata hai. Final logo aaye to public/ ki icon files badlo, bas. */
export const BRAND = 'IPOLagao'
export const LOGO_SRC = '/icon-192.png'

export function Logo({ size = 32 }: { size?: number }) {
  return <img className="logo" src={LOGO_SRC} width={size} height={size} alt="" style={{ borderRadius: size * 0.24 }} />
}
