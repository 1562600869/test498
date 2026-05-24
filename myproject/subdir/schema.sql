-- TODO(王五): 添加索引优化查询 [HIGH] [2026-06-01]
CREATE TABLE users (
    id INT PRIMARY KEY,
    name VARCHAR(100)
);

-- FIXME: 修复外键约束 [MEDIUM]
-- NOTE: 用户表设计
ALTER TABLE users ADD COLUMN email VARCHAR(255);
