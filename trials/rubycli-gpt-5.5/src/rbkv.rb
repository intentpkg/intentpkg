#!/usr/bin/env ruby
# frozen_string_literal: true

require "json"
require "tempfile"

module RBKV
  NAME = "rbkv"
  VERSION = "0.1.0"
  STORE_ENV = "RBKV_STORE"
  STORE_DEFAULT = "rbkv.json"
  CLEAR_PROMPT = "clear all pairs? [y/N]"

  SUCCESS = 0
  USAGE_ERROR = 2
  NOT_FOUND = 4

  module_function

  def run(argv, input: $stdin, out: $stdout, err: $stderr, env: ENV)
    command = argv[0]
    args = argv[1..] || []

    case command
    when "version"
      return usage(err, "version accepts no arguments") unless args.empty?

      out.puts(JSON.generate({ "name" => NAME, "version" => VERSION }))
      SUCCESS
    when "set"
      return usage(err, "set requires key and value") unless args.length == 2

      key, value = args
      store = load_store(store_path(env), err)
      store[key] = value
      write_store(store_path(env), store, err)
      SUCCESS
    when "get"
      return usage(err, "get requires key") unless args.length == 1

      key = args[0]
      store = load_store(store_path(env), err)
      return not_found(err, key) unless store.key?(key)

      out.puts(store[key])
      SUCCESS
    when "del"
      return usage(err, "del requires key") unless args.length == 1

      key = args[0]
      store = load_store(store_path(env), err)
      return not_found(err, key) unless store.key?(key)

      store.delete(key)
      write_store(store_path(env), store, err)
      SUCCESS
    when "list"
      return usage(err, "list accepts no arguments") unless args.empty?

      out.puts(JSON.generate(load_store(store_path(env), err)))
      SUCCESS
    when "clear"
      return usage(err, "clear accepts no arguments") unless args.empty?

      err.print(CLEAR_PROMPT)
      reply = input.gets
      write_store(store_path(env), {}, err) if reply&.chomp == "y"
      SUCCESS
    when nil
      usage(err, "missing command")
    else
      usage(err, "unknown command: #{command}")
    end
  rescue SystemExit
    raise
  rescue StandardError => e
    err.puts("error: #{e.message}")
    USAGE_ERROR
  end

  def store_path(env)
    value = env[STORE_ENV]
    value.nil? || value.empty? ? STORE_DEFAULT : value
  end

  def load_store(path, err)
    return {} unless File.exist?(path)

    data = JSON.parse(File.read(path))
    unless data.is_a?(Hash) && data.all? { |key, value| key.is_a?(String) && value.is_a?(String) }
      err.puts("error: store must be a JSON object with string keys and values")
      exit USAGE_ERROR
    end

    data
  rescue JSON::ParserError => e
    err.puts("error: invalid JSON store: #{e.message}")
    exit USAGE_ERROR
  end

  def write_store(path, store, err)
    directory = File.dirname(path)
    basename = File.basename(path)

    Tempfile.create([".#{basename}.", ".tmp"], directory) do |tmp|
      tmp.write(JSON.generate(store))
      tmp.write("\n")
      tmp.flush
      tmp.fsync
      tmp.close
      File.rename(tmp.path, path)
    end
  rescue SystemCallError => e
    err.puts("error: could not write store: #{e.message}")
    exit USAGE_ERROR
  end

  def usage(err, message)
    err.puts("usage error: #{message}")
    USAGE_ERROR
  end

  def not_found(err, key)
    err.puts("not found: #{key}")
    NOT_FOUND
  end
end

exit RBKV.run(ARGV) if __FILE__ == $PROGRAM_NAME
