import { hashPassword, needsRehash, verifyPassword } from './password';

describe('password', () => {
  it('hashes with argon2id and never stores the plain password', async () => {
    // Arrange
    const password = 'correct-horse';

    // Act
    const hash = await hashPassword(password);

    // Assert
    expect(hash).toMatch(/^\$argon2id\$/);
    expect(hash).not.toContain(password);
  });

  it('uses a random salt, so the same password gives different hashes', async () => {
    // Arrange
    const password = 'correct-horse';

    // Act
    const [a, b] = await Promise.all([hashPassword(password), hashPassword(password)]);

    // Assert
    expect(a).not.toBe(b);
  });

  it('verifies the right password and rejects a wrong one', async () => {
    // Arrange
    const hash = await hashPassword('correct-horse');

    // Act
    const right = await verifyPassword('correct-horse', hash);
    const wrong = await verifyPassword('battery-staple', hash);

    // Assert
    expect(right).toBe(true);
    expect(wrong).toBe(false);
  });

  it('flags hashes made with weaker parameters for rehash', async () => {
    // Arrange
    const current = await hashPassword('correct-horse');
    const weak = '$argon2id$v=19$m=4096,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA';

    // Act / Assert
    expect(needsRehash(current)).toBe(false);
    expect(needsRehash(weak)).toBe(true);
  });
});
