import * as argon2 from 'argon2';

// argon2id with explicit parameters (above OWASP's minimum of 19 MiB / t=2 / p=1).
// The PHC string it produces ("$argon2id$v=19$m=...,t=...,p=...$salt$hash") carries the
// parameters and a random salt, so the cost can be raised later without breaking old hashes.
const OPTIONS: argon2.HashOptions & { raw?: false } = {
  type: argon2.argon2id,
  memoryCost: 65536, // 64 MiB
  timeCost: 3,
  parallelism: 1,
};

export function hashPassword(password: string): Promise<string> {
  return argon2.hash(password, OPTIONS);
}

export function verifyPassword(password: string, stored: string): Promise<boolean> {
  return argon2.verify(stored, password);
}

// True when the stored hash was made with weaker parameters than OPTIONS:
// rehash and save it after a successful login.
export function needsRehash(stored: string): boolean {
  return argon2.needsRehash(stored, OPTIONS);
}
