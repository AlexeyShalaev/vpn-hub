"""A pairing code may wait for a television that comes for it."""

import sqlalchemy as sa
from alembic import op

revision = "9c41e7d2ab58"
down_revision = "2f7a51c8be36"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column(
        "device_pairings", sa.Column("waiting", sa.Boolean(), nullable=False, server_default=sa.text("false"))
    )


def downgrade() -> None:
    op.drop_column("device_pairings", "waiting")
