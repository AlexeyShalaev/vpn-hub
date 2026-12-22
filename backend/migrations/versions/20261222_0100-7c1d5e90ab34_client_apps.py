"""Client apps: device tokens, one-time pairing codes and the shared list of direct sites."""

import sqlalchemy as sa
from alembic import op

revision = "7c1d5e90ab34"
down_revision = "c9f07857b58c"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "device_apps",
        sa.Column("device_id", sa.String(32), sa.ForeignKey("devices.id", ondelete="CASCADE"), primary_key=True),
        sa.Column("kind", sa.String(8), nullable=False),
        sa.Column("token_hash", sa.String(64), nullable=False, unique=True),
        sa.Column("app_version", sa.String(32), nullable=False),
        sa.Column("os_version", sa.String(64), nullable=False),
        sa.Column("connected_at", sa.Float(), nullable=False),
        sa.Column("last_seen_at", sa.Float()),
    )
    op.create_table(
        "device_pairings",
        sa.Column("code_hash", sa.String(64), primary_key=True),
        sa.Column("user_id", sa.String(32), sa.ForeignKey("users.id", ondelete="CASCADE"), nullable=False, index=True),
        sa.Column("device_name", sa.String(120), nullable=False),
        sa.Column("created_by", sa.String(32), nullable=False),
        sa.Column("expires_at", sa.Float(), nullable=False, index=True),
    )
    op.create_table(
        "direct_sites",
        sa.Column("value", sa.String(253), primary_key=True),
        sa.Column("position", sa.Integer(), nullable=False),
    )


def downgrade() -> None:
    op.drop_table("direct_sites")
    op.drop_table("device_pairings")
    op.drop_table("device_apps")
