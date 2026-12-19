import { INestApplication } from '@nestjs/common';
import { getDrizzleToken } from '@nestjs/drizzle';
import { Test } from '@nestjs/testing';
import { eq, like, sql } from 'drizzle-orm';
import type { NodePgDatabase } from 'drizzle-orm/node-postgres';
import request from 'supertest';
import { AppModule } from '../src/app.module';
import { outboxUsers, users } from '../src/db/schema';

describe('POST /users (integration)', () => {
  let app: INestApplication;
  let db: NodePgDatabase;
  const prefix = `int-create-${Date.now()}`;
  const emailOf = (name: string) => `${prefix}-${name}@example.com`;
  const post = (body: object) =>
    request(app.getHttpServer()).post('/users').send(body);
  const outboxOf = (userId: string) =>
    db.select().from(outboxUsers).where(eq(outboxUsers.userId, userId));

  beforeAll(async () => {
    const moduleRef = await Test.createTestingModule({
      imports: [AppModule],
    }).compile();
    app = moduleRef.createNestApplication();
    await app.init();
    db = app.get<NodePgDatabase>(getDrizzleToken());

    // Test-only trigger: the outbox insert fails for the "-rollback@" email,
    // so we can prove the user insert is rolled back with it.
    await db.execute(sql.raw(`
      CREATE OR REPLACE FUNCTION int_test_fail_outbox() RETURNS trigger AS $$
      BEGIN
        IF NEW.payload->>'email' LIKE '${prefix}-rollback@%' THEN
          RAISE EXCEPTION 'forced outbox failure';
        END IF;
        RETURN NEW;
      END; $$ LANGUAGE plpgsql;
      CREATE TRIGGER int_test_fail_outbox BEFORE INSERT ON outbox_users
        FOR EACH ROW EXECUTE FUNCTION int_test_fail_outbox();
    `));
  });

  afterAll(async () => {
    await db.execute(sql`DROP TRIGGER IF EXISTS int_test_fail_outbox ON outbox_users`);
    await db.execute(sql`DROP FUNCTION IF EXISTS int_test_fail_outbox()`);
    await db.execute(sql`
      DELETE FROM outbox_users WHERE user_id IN
        (SELECT id FROM users WHERE email LIKE ${prefix + '%'})`);
    await db.delete(users).where(like(users.email, `${prefix}%`));
    await app.close();
  });

  it('creates the user and its NEW_USER_REGISTERED outbox event', async () => {
    // Arrange
    const body = { name: 'Ada', email: emailOf('ok'), password: 'correct-horse' };

    // Act
    const response = await post(body);

    // Assert: response
    expect(response.status).toBe(201);
    expect(response.body).toMatchObject({ name: 'Ada', email: body.email });
    expect(response.body).not.toHaveProperty('password');
    expect(response.body).not.toHaveProperty('passwordHash');

    // Assert: the user was stored with a hashed password
    const [stored] = await db.select().from(users).where(eq(users.id, response.body.id));
    expect(stored.passwordHash).not.toContain(body.password);

    // Assert: exactly one pending event, with no password in the payload
    const events = await outboxOf(response.body.id);
    expect(events).toHaveLength(1);
    expect(events[0]).toMatchObject({
      eventType: 'NEW_USER_REGISTERED',
      status: 'PENDING',
      publishedAt: null,
    });
    expect(events[0].payload).toMatchObject({ id: response.body.id, email: body.email });
    expect(JSON.stringify(events[0].payload)).not.toContain('password');
  });

  it('answers 409 for a duplicate email (case-insensitive) and writes no second event', async () => {
    // Arrange
    const email = emailOf('dup');
    const first = await post({ name: 'First', email, password: 'correct-horse' });

    // Act
    const second = await post({
      name: 'Second',
      email: email.toUpperCase(),
      password: 'correct-horse',
    });

    // Assert
    expect(first.status).toBe(201);
    expect(second.status).toBe(409);
    const rows = await db.select().from(users).where(eq(users.email, email));
    expect(rows).toHaveLength(1);
    expect(await outboxOf(first.body.id)).toHaveLength(1);
  });

  it('rolls back the user when the outbox insert fails', async () => {
    // Arrange: the trigger from beforeAll makes the outbox insert fail for this email
    const email = emailOf('rollback');

    // Act
    const response = await post({ name: 'Grace', email, password: 'correct-horse' });

    // Assert: the request failed and the user was NOT left behind
    expect(response.status).toBe(500);
    const rows = await db.select().from(users).where(eq(users.email, email));
    expect(rows).toHaveLength(0);
  });

  it.each([
    ['an invalid email', { name: 'A', email: 'not-an-email', password: 'correct-horse' }],
    ['a short password', { name: 'A', email: 'a@example.com', password: 'short' }],
    ['a missing name', { email: 'a@example.com', password: 'correct-horse' }],
  ])('rejects %s with 400', async (_label, body) => {
    // Arrange: body from the table above

    // Act
    const response = await post(body);

    // Assert
    expect(response.status).toBe(400);
  });
});
