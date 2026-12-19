import { sql } from 'drizzle-orm';
import {
  index,
  jsonb,
  pgEnum,
  pgTable,
  primaryKey,
  text,
  timestamp,
  uniqueIndex,
  uuid,
} from 'drizzle-orm/pg-core';

export const users = pgTable(
  'users',
  {
    id: uuid().primaryKey().default(sql`uuidv7()`),
    name: text().notNull(),
    email: text().notNull(),
    passwordHash: text('password_hash').notNull(),
    createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp('updated_at', { withTimezone: true })
      .notNull()
      .defaultNow()
      .$onUpdate(() => new Date()),
  },
  (t) => [uniqueIndex('users_email_unique_idx').on(sql`lower(${t.email})`)],
);

export type User = typeof users.$inferSelect;
export type NewUser = typeof users.$inferInsert;

export const outboxEventType = pgEnum('outbox_event_type', [
  'NEW_USER_REGISTERED',
  'USER_UPDATED',
]);

export const outboxStatus = pgEnum('outbox_status', ['PENDING', 'PUBLISHED', 'FAILED']);

export const outboxUsers = pgTable(
  'outbox_users',
  {
    id: uuid().primaryKey().default(sql`uuidv7()`),
    eventType: outboxEventType('event_type').notNull(),
    userId: uuid('user_id')
      .notNull()
      .references(() => users.id),
    payload: jsonb().notNull(),
    status: outboxStatus().notNull().default('PENDING'),
    createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow(),
    publishedAt: timestamp('published_at', { withTimezone: true }),
  },
  (t) => [
    // serves the relay's "next pending events, oldest first" query (uuidv7 ids sort by time)
    index('outbox_users_pending_idx').on(t.id).where(sql`${t.status} = 'PENDING'`),
  ],
);

export type OutboxUser = typeof outboxUsers.$inferSelect;
export type NewOutboxUser = typeof outboxUsers.$inferInsert;

// Idempotency keys of the consumers: one row per (consumer, message) already handled.
// The consumer inserts here in the same transaction as its work, so a redelivered
// message hits the primary key and is skipped.
export const processedMessages = pgTable(
  'processed_messages',
  {
    consumer: text().notNull(),
    messageId: uuid('message_id').notNull(),
    processedAt: timestamp('processed_at', { withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [primaryKey({ columns: [t.consumer, t.messageId] })],
);
