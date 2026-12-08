// The team's own lint step: fail on a tab character in src/.
import { readdirSync, readFileSync } from 'node:fs';

let bad = 0;
for (const name of readdirSync('src')) {
  if (readFileSync(`src/${name}`, 'utf8').includes('\t')) {
    console.error(`src/${name}: tab character`);
    bad++;
  }
}
process.exit(bad ? 1 : 0);
