import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

const schema = join(__dirname, '../../apps/server/internal/kumaimport/kumaimporttest/kuma-2.5.3.sql');

type Row = Record<string, string | number>;

// Makes the kuma.db of an Uptime Kuma 2.5.3 install at path, with the tables of a real one. fill adds
// the rows; the columns it leaves out get what Uptime Kuma's tables give them.
export function writeKumaDatabase(path: string, fill: (insert: (table: string, row: Row) => number) => void) {
  const db = new DatabaseSync(path);
  try {
    db.exec(readFileSync(schema, 'utf8'));
    fill((table, row) => {
      const columns = Object.keys(row);
      const statement = db.prepare(
        `INSERT INTO "${table}" (${columns.map((c) => `"${c}"`).join(', ')}) VALUES (${columns.map(() => '?').join(', ')})`,
      );
      return Number(statement.run(...Object.values(row)).lastInsertRowid);
    });
  } finally {
    db.close();
  }
}
