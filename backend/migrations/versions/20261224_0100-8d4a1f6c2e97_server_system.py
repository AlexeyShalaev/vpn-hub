"""What Hub knows about the operating system of a server, and the progress of its update."""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "8d4a1f6c2e97"
down_revision = "5e2c8b7a91d4"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("servers", sa.Column("system_info", sa.JSON().with_variant(JSONB, "postgresql"), nullable=True))
    op.add_column("servers", sa.Column("system_update", sa.JSON().with_variant(JSONB, "postgresql"), nullable=True))


def downgrade() -> None:
    op.drop_column("servers", "system_update")
    op.drop_column("servers", "system_info")
