"""The proxy for Telegram on a server and the links of people to it."""

import sqlalchemy as sa
from alembic import op

revision = "b83d5f0e61c7"
down_revision = "9c41e7d2ab58"
branch_labels = None
depends_on = None

_NOW = sa.text("timezone('UTC', now())")


def upgrade() -> None:
    op.create_table(
        "telegram_proxies",
        sa.Column("server_id", sa.String(32), sa.ForeignKey("servers.id", ondelete="CASCADE"), primary_key=True),
        sa.Column("state", sa.String(16), nullable=False),
        sa.Column("step", sa.String(16), nullable=False),
        sa.Column("error", sa.Text(), nullable=True),
        sa.Column("error_code", sa.String(48), nullable=True),
        sa.Column("port", sa.Integer(), nullable=True),
        sa.Column("site", sa.String(253), nullable=False),
        sa.Column("version", sa.String(48), nullable=True),
        sa.Column("running", sa.Boolean(), nullable=False),
        sa.Column("pending", sa.Boolean(), nullable=False),
        sa.Column("telegram_ok", sa.Boolean(), nullable=True),
        sa.Column("port_ok", sa.Boolean(), nullable=True),
        sa.Column("checked_at", sa.Float(), nullable=True),
        sa.Column("idle_secret_encrypted", sa.Text(), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=_NOW, nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=_NOW, nullable=False),
    )
    op.create_table(
        "telegram_links",
        sa.Column("id", sa.String(32), primary_key=True),
        sa.Column(
            "server_id", sa.String(32), sa.ForeignKey("servers.id", ondelete="CASCADE"), nullable=False, index=True
        ),
        sa.Column("user_id", sa.String(32), sa.ForeignKey("users.id", ondelete="CASCADE"), nullable=False, index=True),
        sa.Column("secret_encrypted", sa.Text(), nullable=False),
        sa.Column("created_at", sa.Float(), nullable=False),
        sa.Column("handed_to", sa.Text(), nullable=True),
        sa.Column("last_seen_at", sa.Float(), nullable=True),
        sa.Column("octets", sa.BigInteger(), nullable=False),
        sa.UniqueConstraint("server_id", "user_id", name="telegram_links_uq"),
    )


def downgrade() -> None:
    op.drop_table("telegram_links")
    op.drop_table("telegram_proxies")
