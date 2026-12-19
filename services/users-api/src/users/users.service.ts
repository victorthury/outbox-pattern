import { Injectable } from '@nestjs/common';
import { InjectDrizzle } from '@nestjs/drizzle';
import { asc, gt } from 'drizzle-orm';
import type { NodePgDatabase } from 'drizzle-orm/node-postgres';
import { users } from '../db/schema';
import type { ListUsersDto } from './dto/list-users.dto';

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
}
