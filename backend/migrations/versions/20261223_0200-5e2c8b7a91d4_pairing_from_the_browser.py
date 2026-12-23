"""A pairing code may be bound to the app that asked for it in the browser."""

import sqlalchemy as sa
from alembic import op

revision = "5e2c8b7a91d4"
down_revision = "3a9f4c61d7e2"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("device_pairings", sa.Column("challenge", sa.String(43), nullable=True))


def downgrade() -> None:
    op.drop_column("device_pairings", "challenge")
