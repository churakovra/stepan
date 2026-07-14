ALTER TABLE items
    ADD CONSTRAINT items_category_check
    CHECK (category IN (
        'Еда и напитки',
        'Документы',
        'Транспорт',
        'Жильё',
        'Развлечения',
        'Вещи',
        'Деньги',
        'Другое'
    ));
