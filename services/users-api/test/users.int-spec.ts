import { INestApplication } from '@nestjs/common';
import { getDrizzleToken } from '@nestjs/drizzle';
import { Test } from '@nestjs/testing';
import { like } from 'drizzle-orm';
import type { NodePgDatabase } from 'drizzle-orm/node-postgres';
import request from 'supertest';
import { AppModule } from '../src/app.module';
import { users } from '../src/db/schema';

type Page = { users: { id: string; email: string }[]; nextCursor: string | null };

describe('GET /users (integration)', () => {
  let app: INestApplication;
  let db: NodePgDatabase;
  const prefix = `int-test-${Date.now()}`;
  const emails = [1, 2, 3].map((n) => `${prefix}-${n}@example.com`);

  const getPage = async (query: Record<string, string | number> = {}) =>
    (await request(app.getHttpServer()).get('/users').query(query).expect(200))
      .body as Page;

  beforeAll(async () => {
    const moduleRef = await Test.createTestingModule({
      imports: [AppModule],
    }).compile();
    app = moduleRef.createNestApplication();
    await app.init();
    db = app.get<NodePgDatabase>(getDrizzleToken());
    for (const email of emails) {
      await db
        .insert(users)
        .values({ name: 'Int Test', email, passwordHash: 'not-a-real-hash' });
    }
  });

  afterAll(async () => {
    await db.delete(users).where(like(users.email, `${prefix}%`));
    await app.close();
  });

  it('returns { users, nextCursor } without exposing the password hash', async () => {
    // Arrange: the seeded users are already in the database (beforeAll)

    // Act
    const body = await getPage({ limit: 100 });

    // Assert
    expect(Array.isArray(body.users)).toBe(true);
    expect(body).toHaveProperty('nextCursor');
    for (const user of body.users) {
      expect(user).not.toHaveProperty('passwordHash');
      expect(user).not.toHaveProperty('password_hash');
    }
  });

  it('returns a nextCursor when there are more users than the limit', async () => {
    // Arrange: 3 users were seeded, so a page of 1 cannot be the last one

    // Act
    const body = await getPage({ limit: 1 });

    // Assert
    expect(body.users).toHaveLength(1);
    expect(body.nextCursor).toBe(body.users[0].id);
  });

  it('walks every page by cursor, in id order, without repeats', async () => {
    // Arrange
    const seen: { id: string; email: string }[] = [];
    let cursor: string | null = null;
    let pages = 0;

    // Act: follow nextCursor until the last page (nextCursor === null)
    do {
      const body: Page = await getPage({ limit: 2, ...(cursor ? { cursor } : {}) });
      expect(body.users.length).toBeLessThanOrEqual(2);
      seen.push(...body.users);
      cursor = body.nextCursor;
      pages++;
    } while (cursor);

    // Assert
    const ids = seen.map((u) => u.id);
    expect(new Set(ids).size).toBe(ids.length); // no repeats
    expect(ids).toEqual([...ids].sort()); // id order
    expect(seen.map((u) => u.email)).toEqual(expect.arrayContaining(emails)); // nothing skipped
    expect(pages).toBeGreaterThanOrEqual(2);
  });

  it('rejects an invalid cursor with 400', async () => {
    // Arrange
    const invalidCursor = 'abc';

    // Act
    const response = await request(app.getHttpServer()).get(
      `/users?cursor=${invalidCursor}`,
    );

    // Assert
    expect(response.status).toBe(400);
  });

  it('rejects a non-numeric limit with 400', async () => {
    // Arrange
    const invalidLimit = 'abc';

    // Act
    const response = await request(app.getHttpServer()).get(
      `/users?limit=${invalidLimit}`,
    );

    // Assert
    expect(response.status).toBe(400);
  });
});
