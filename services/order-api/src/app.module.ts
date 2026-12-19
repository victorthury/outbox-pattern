import { Module } from '@nestjs/common';
import { DbModule } from './db/db.module';
import { OrdersModule } from './orders/orders.module';

@Module({
  imports: [DbModule, OrdersModule],
})
export class AppModule {}
