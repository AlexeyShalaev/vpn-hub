"""Last accepted provider plan snapshot per catalog source, kept across restarts."""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "5b7e2c9d4a13"
down_revision = "119de45f139a"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "provider_plan_snapshots",
        sa.Column("provider_id", sa.String(64), primary_key=True),
        sa.Column("fetched_at", sa.BigInteger(), nullable=False),
        sa.Column("plans", JSONB(), nullable=False),
        sa.Column("pending_digest", sa.String(64)),
        sa.Column("pending_count", sa.Integer()),
    )


def downgrade() -> None:
    op.drop_table("provider_plan_snapshots")
