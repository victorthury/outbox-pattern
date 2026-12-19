import {
  Body,
  Controller,
  DefaultValuePipe,
  Get,
  Post,
  ParseIntPipe,
  ParseUUIDPipe,
  Query,
} from '@nestjs/common';
import { ApiConflictResponse, ApiCreatedResponse, ApiOkResponse, ApiQuery } from '@nestjs/swagger';
import { ListUsersDto } from './dto/list-users.dto';
import { UserDto } from './dto/user.dto';
import { createUserSchema, type CreateUser } from './users.schemas';
import { DEFAULT_LIMIT, MAX_LIMIT, UsersService } from './users.service';

@Controller('users')
export class UsersController {
  constructor(private readonly usersService: UsersService) {}

  @Get()
  @ApiQuery({ name: 'cursor', required: false, description: 'nextCursor of the previous page' })
  @ApiQuery({
    name: 'limit',
    required: false,
    description: `Page size, 1 to ${MAX_LIMIT} (default ${DEFAULT_LIMIT})`,
  })
  @ApiOkResponse({ type: ListUsersDto })
  findAll(
    @Query('cursor', new ParseUUIDPipe({ optional: true })) cursor?: string,
    @Query('limit', new DefaultValuePipe(DEFAULT_LIMIT), ParseIntPipe) limit?: number,
  ): Promise<ListUsersDto> {
    return this.usersService.findAll(cursor, limit);
  }

  @Post()
  @ApiCreatedResponse({ type: UserDto })
  @ApiConflictResponse({ description: 'Email already registered' })
  create(@Body({ schema: createUserSchema }) body: CreateUser): Promise<UserDto> {
    return this.usersService.create(body);
  }
}
