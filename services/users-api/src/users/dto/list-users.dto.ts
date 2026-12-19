import { ApiProperty } from '@nestjs/swagger';
import { UserDto } from './user.dto';

export class ListUsersDto {
  @ApiProperty({ type: [UserDto] }) users!: UserDto[];

  @ApiProperty({
    type: String,
    format: 'uuid',
    nullable: true,
    description: 'Pass as `cursor` to get the next page; null on the last page.',
  })
  nextCursor!: string | null;
}
