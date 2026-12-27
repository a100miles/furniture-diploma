/** Smooth random fields that repeat, one in each colour channel: where paint runs fast, slow, thick or thin. */
export function clouds(size = 256) {
  const data = new Uint8Array(size * size * 4);
  let seed = 7;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  for (let channel = 0; channel < 4; channel++) {
    const sum = new Float32Array(size * size);
    let low = Infinity, high = -Infinity;
    for (let cells = 4, weight = 1; cells <= 64; cells *= 2, weight *= .55) {
      const grid = Float32Array.from({ length: cells * cells }, random), wide = size / cells;
      for (let y = 0; y < size; y++) {
        const j = Math.floor(y / wide), above = j * cells, below = (j + 1) % cells * cells, q = y / wide - j, v = q * q * (3 - 2 * q);
        for (let x = 0; x < size; x++) {
          const i = Math.floor(x / wide), next = (i + 1) % cells, p = x / wide - i, u = p * p * (3 - 2 * p);
          const top = grid[above + i] + (grid[above + next] - grid[above + i]) * u, bottom = grid[below + i] + (grid[below + next] - grid[below + i]) * u;
          sum[y * size + x] += weight * (top + (bottom - top) * v);
        }
      }
    }
    for (const value of sum) { if (value < low) low = value; if (value > high) high = value; }
    for (let i = 0; i < sum.length; i++) data[i * 4 + channel] = (sum[i] - low) / (high - low) * 255;
  }
  return data;
}
