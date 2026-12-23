"""A pairing code may be for a device that already exists."""

import sqlalchemy as sa
from alembic import op

revision = "3a9f4c61d7e2"
down_revision = "7c1d5e90ab34"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column(
        "device_pairings",
        sa.Column("device_id", sa.String(32), sa.ForeignKey("devices.id", ondelete="CASCADE"), nullable=True),
    )


def downgrade() -> None:
    op.drop_column("device_pairings", "device_id")
