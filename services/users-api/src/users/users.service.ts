import { ConflictException, Injectable } from '@nestjs/common';
import { InjectDrizzle } from '@nestjs/drizzle';
import { asc, gt } from 'drizzle-orm';
import type { NodePgDatabase } from 'drizzle-orm/node-postgres';
import { outboxUsers, users } from '../db/schema';
import type { ListUsersDto } from './dto/list-users.dto';
import type { UserDto } from './dto/user.dto';
import { hashPassword } from './password';
import type { CreateUser } from './users.schemas';

export const DEFAULT_LIMIT = 20;
export const MAX_LIMIT = 100;

@Injectable()
export class UsersService {
  constructor(@InjectDrizzle() private readonly db: NodePgDatabase) {}

  // Cursor pagination: `cursor` is the id of the last user of the previous page.
  // We fetch one extra row to know whether there is a next page, without a COUNT(*).
  async findAll(cursor?: string, limit = DEFAULT_LIMIT): Promise<ListUsersDto> {
    const pageSize = Math.min(Math.max(limit, 1), MAX_LIMIT);

    // Explicit columns: passwordHash must never leave the service.
    const rows = await this.db
      .select({
        id: users.id,
        name: users.name,
        email: users.email,
        createdAt: users.createdAt,
        updatedAt: users.updatedAt,
      })
      .from(users)
      .where(cursor ? gt(users.id, cursor) : undefined)
      .orderBy(asc(users.id))
      .limit(pageSize + 1);

    const hasMore = rows.length > pageSize;
    const page = hasMore ? rows.slice(0, pageSize) : rows;

    return {
      users: page,
      nextCursor: hasMore ? page[page.length - 1].id : null,
    };
  }

  // The user and its outbox event are written in ONE transaction: either both exist or neither.
  // Nothing slow (HTTP, queue) runs inside it; the relay publishes the event later.
  async create(input: CreateUser): Promise<UserDto> {
    const passwordHash = await hashPassword(input.password); // CPU work, before opening the transaction

    try {
      return await this.db.transaction(async (tx) => {
        const [user] = await tx
          .insert(users)
          .values({ name: input.name, email: input.email, passwordHash })
          .returning({
            id: users.id,
            name: users.name,
            email: users.email,
            createdAt: users.createdAt,
            updatedAt: users.updatedAt,
          });

        await tx.insert(outboxUsers).values({
          eventType: 'NEW_USER_REGISTERED',
          userId: user.id,
          payload: user, // never includes the password hash
        });

        return user;
      });
    } catch (error) {
      if (isUniqueViolation(error)) {
        throw new ConflictException('Email already registered');
      }
      throw error;
    }
  }
}

// Drizzle wraps the driver error: the PostgreSQL code (23505) is on the error or on its cause chain.
function isUniqueViolation(error: unknown): boolean {
  for (let e = error as { code?: string; cause?: unknown } | undefined; e; e = e.cause as typeof e) {
    if (e.code === '23505') return true;
  }
  return false;
}
