"""The switch of the mode in the menu belongs to the account, not to a browser."""

import sqlalchemy as sa
from alembic import op

revision = "4e8b2c7d91a3"
down_revision = "b83d5f0e61c7"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("users", sa.Column("menu_role_switch", sa.Boolean(), nullable=True))


def downgrade() -> None:
    op.drop_column("users", "menu_role_switch")
