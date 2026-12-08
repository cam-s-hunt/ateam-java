// total returns the sum of the line amounts, ignoring lines marked void.
export function total(lines) {
  let sum = 0;
  for (const line of lines) {
    if (!line.void) sum += line.amount;
  }
  return sum;
}
