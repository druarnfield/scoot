# Chunks by region, and SSAS with no chunks: both refused (fake SSAS server)

pipelines/measures.yaml

    source: cube
    language: dax
    query: EVALUATE FILTER(Sales, Sales[Region] = <<chunk>>)
    chunks:
      type: text
      values: [North, South]
    target: demo.dst
    strategy: group_replace
    group_by: [Month]
    window:
      column: Month
      period: month
      length: 2

    $ scoot run
    failed: invalid_chunk_values: the chunk values of the query could not be taken from its values statement on the source cube: the pipeline has a window, which picks chunks by their period, and the chunk value North is not a month

pipelines/measures.yaml

    source: cube
    language: dax
    query: EVALUATE Sales
    target: demo.dst
    strategy: group_replace
    group_by: [Month]
    window:
      column: Month
      period: month
      length: 2

    $ scoot validate
    pipelines/measures.yaml:8: window: an SSAS pipeline needs chunks to take a window, one chunk value for each period: scoot cannot add a filter to a DAX or MDX statement, and picks the chunks to read instead
    1 problem in 4 files checked.
    Environment variables referenced: CUBE_PASSWORD, SCOOT_TEST_MSSQL_HOST, SCOOT_TEST_MSSQL_PASSWORD, SCOOT_TEST_MSSQL_PORT, SCOOT_TEST_MSSQL_USER
