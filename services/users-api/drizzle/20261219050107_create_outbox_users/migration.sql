CREATE TYPE "outbox_event_type" AS ENUM('NEW_USER_REGISTERED', 'USER_UPDATED');--> statement-breakpoint
CREATE TYPE "outbox_status" AS ENUM('PENDING', 'PUBLISHED', 'FAILED');--> statement-breakpoint
CREATE TABLE "outbox_users" (
	"id" uuid PRIMARY KEY DEFAULT uuidv7(),
	"event_type" "outbox_event_type" NOT NULL,
	"user_id" uuid NOT NULL,
	"payload" jsonb NOT NULL,
	"status" "outbox_status" DEFAULT 'PENDING'::"outbox_status" NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"published_at" timestamp with time zone
);
--> statement-breakpoint
CREATE INDEX "outbox_users_pending_idx" ON "outbox_users" ("id") WHERE "status" = 'PENDING';--> statement-breakpoint
ALTER TABLE "outbox_users" ADD CONSTRAINT "outbox_users_user_id_users_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users"("id");