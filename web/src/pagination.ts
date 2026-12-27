// XCPCIO renders the first, current and last page itself. The remaining
// zero-based indices are consecutive, with a non-clickable gap on either side.
export function pageLinks(current: number, total: number) {
  let first = 1
  let last = total - 2
  if (total > 7) {
    if (current <= 3) last = 4
    else if (current >= total - 4) first = total - 5
    else {
      first = current - 1
      last = current + 1
    }
  }
  const left: (number | null)[] = []
  const right: (number | null)[] = []
  if (first > 1) left.push(null)
  for (let i = first; i <= last; i++) {
    if (i < current) left.push(i)
    if (i > current) right.push(i)
  }
  if (last < total - 2) right.push(null)
  return { left, right }
}
