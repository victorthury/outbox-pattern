CREATE TABLE "processed_messages" (
	"consumer" text,
	"message_id" uuid,
	"processed_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "processed_messages_pkey" PRIMARY KEY("consumer","message_id")
);
